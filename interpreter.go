package easelang

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

type RuntimeError struct {
	Message string
	Line    int
	Column  int
}

func (e *RuntimeError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
	}
	return e.Message
}

type ReturnValue struct {
	Value any
}

type BreakValue struct{}

type Environment struct {
	values map[string]any
	outer  *Environment
}

func NewEnvironment(outer *Environment) *Environment {
	return &Environment{values: make(map[string]any), outer: outer}
}

func (e *Environment) Define(name string, value any) { e.values[name] = value }

func (e *Environment) Get(name string) (any, bool) {
	if value, ok := e.values[name]; ok {
		return value, true
	}
	if e.outer != nil {
		return e.outer.Get(name)
	}
	return nil, false
}

func (e *Environment) Set(name string, value any) bool {
	if _, ok := e.values[name]; ok {
		e.values[name] = value
		return true
	}
	if e.outer != nil {
		return e.outer.Set(name, value)
	}
	return false
}

type BuiltinFunction struct {
	Name string
	Fn   func(args []any) (any, error)
}

type BuiltinNamespace struct {
	Name     string
	Callable callable
	Members  map[string]any
}

type Function struct {
	Name        string
	Params      []string
	Body        []Statement
	Closure     *Environment
	Interpreter *Interpreter
}

type LambdaFunction struct {
	Params      []string
	Body        Expr
	Closure     *Environment
	Interpreter *Interpreter
}

type Interpreter struct {
	Globals   *Environment
	Reader    io.Reader
	bufReader *bufio.Reader
	Writer    io.Writer
}

func NewInterpreter(reader io.Reader, writer io.Writer) *Interpreter {
	if reader == nil {
		reader = os.Stdin
	}
	if writer == nil {
		writer = os.Stdout
	}
	i := &Interpreter{Globals: NewEnvironment(nil), Reader: reader, bufReader: bufio.NewReader(reader), Writer: writer}
	i.installBuiltins()
	return i
}

func Execute(source string, reader io.Reader, writer io.Writer) error {
	tokens, err := Lexer(source)
	if err != nil {
		return err
	}
	program, err := Parse(tokens)
	if err != nil {
		return err
	}
	_, err = NewInterpreter(reader, writer).ExecuteProgram(program)
	return err
}

func (i *Interpreter) ExecuteProgram(program *Program) (any, error) {
	return i.executeBlock(program.Statements, i.Globals)
}

func (i *Interpreter) installBuiltins() {
	i.defineBuiltin("output", &BuiltinFunction{Name: "output", Fn: func(args []any) (any, error) {
		fmt.Fprintln(i.Writer, formatValues(args))
		return nil, nil
	}})
	i.defineBuiltin("ask", &BuiltinFunction{Name: "ask", Fn: func(args []any) (any, error) {
		if len(args) > 0 {
			fmt.Fprint(i.Writer, formatValue(args[0]))
		}
		text, err := i.readInputLine()
		if err != nil {
			return nil, err
		}
		return inferInput(text), nil
	}})

	i.defineBuiltin("range", &BuiltinFunction{Name: "range", Fn: func(args []any) (any, error) {
		if len(args) == 0 || len(args) > 3 {
			return nil, &RuntimeError{Message: "range expects 1 to 3 arguments"}
		}
		toInt := func(v any) (int64, error) {
			n, ok := numericInt(v)
			if !ok {
				return 0, &RuntimeError{Message: "range arguments must be integers"}
			}
			return n, nil
		}
		start, end, step := int64(0), int64(0), int64(1)
		var err error
		if len(args) == 1 {
			end, err = toInt(args[0])
		} else {
			start, err = toInt(args[0])
			end, err = toInt(args[1])
		}
		if err == nil && len(args) == 3 {
			step, err = toInt(args[2])
		}
		if err != nil {
			return nil, err
		}
		if step == 0 {
			return nil, &RuntimeError{Message: "range step cannot be zero"}
		}
		result := []any{}
		if step > 0 {
			for n := start; n < end; n += step {
				result = append(result, n)
			}
		} else {
			for n := start; n > end; n += step {
				result = append(result, n)
			}
		}
		return result, nil
	}})

	i.defineBuiltin("filter", &BuiltinFunction{Name: "filter", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "filter expects a collection and predicate"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "filter expects a list"}
		}
		predicate, ok := args[1].(callable)
		if !ok {
			return nil, &RuntimeError{Message: "filter predicate must be callable"}
		}
		result := []any{}
		for _, item := range items {
			keep, err := predicate.Call([]any{item})
			if err != nil {
				return nil, err
			}
			keepBool, ok := keep.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "filter predicate must return bool"}
			}
			if keepBool {
				result = append(result, item)
			}
		}
		return result, nil
	}})
	i.defineBuiltin("map", &BuiltinFunction{Name: "map", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "map expects a collection and transform"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "map expects a list"}
		}
		transform, ok := args[1].(callable)
		if !ok {
			return nil, &RuntimeError{Message: "map transform must be callable"}
		}
		result := []any{}
		for _, item := range items {
			mapped, err := transform.Call([]any{item})
			if err != nil {
				return nil, err
			}
			result = append(result, mapped)
		}
		return result, nil
	}})
	i.defineBuiltin("mean", &BuiltinFunction{Name: "mean", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "mean expects a collection"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "mean expects a list"}
		}
		if len(items) == 0 {
			return nil, &RuntimeError{Message: "mean of an empty list is undefined"}
		}
		total := 0.0
		for _, item := range items {
			n, ok := numericFloat(item)
			if !ok {
				return nil, &RuntimeError{Message: "mean expects numeric values"}
			}
			if easeTypeName(item) != easeTypeName(items[0]) {
				return nil, &RuntimeError{Message: "mean expects values of one numeric type"}
			}
			total += n
		}
		return total / float64(len(items)), nil
	}})

	i.defineBuiltin("text.split", &BuiltinFunction{Name: "text.split", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "text.split expects text and separator"}
		}
		text, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.split expects text"}
		}
		sep, ok := args[1].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.split separator must be text"}
		}
		parts := strings.Split(text, sep)
		result := make([]any, len(parts))
		for n, part := range parts {
			result[n] = part
		}
		return result, nil
	}})
	i.defineBuiltin("json.parse", &BuiltinFunction{Name: "json.parse", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "json.parse expects text"}
		}
		text, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "json.parse expects text"}
		}
		var value any
		if err := json.Unmarshal([]byte(text), &value); err != nil {
			return nil, &RuntimeError{Message: err.Error()}
		}
		return normalizeJSON(value), nil
	}})
	i.defineBuiltin("json.stringify", &BuiltinFunction{Name: "json.stringify", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "json.stringify expects one value"}
		}
		data, err := json.Marshal(args[0])
		if err != nil {
			return nil, &RuntimeError{Message: err.Error()}
		}
		return string(data), nil
	}})
	i.defineBuiltin("math.round", &BuiltinFunction{Name: "math.round", Fn: func(args []any) (any, error) {
		if len(args) == 0 || len(args) > 2 {
			return nil, &RuntimeError{Message: "math.round expects a number and optional digits"}
		}
		n, ok := numericFloat(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "math.round expects a number"}
		}
		digits := int64(0)
		if len(args) == 2 {
			digits, ok = numericInt(args[1])
			if !ok {
				return nil, &RuntimeError{Message: "math.round digits must be an integer"}
			}
		}
		power := math.Pow(10, float64(digits))
		return math.Round(n*power) / power, nil
	}})
	i.defineBuiltin("random.int", &BuiltinFunction{Name: "random.int", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "random.int expects minimum and maximum"}
		}
		min, okMin := numericInt(args[0])
		max, okMax := numericInt(args[1])
		if !okMin || !okMax || min > max {
			return nil, &RuntimeError{Message: "random.int expects an ordered integer range"}
		}
		lower := big.NewInt(min)
		span := new(big.Int).Sub(big.NewInt(max), lower)
		span.Add(span, big.NewInt(1))
		offset, err := rand.Int(rand.Reader, span)
		if err != nil {
			return nil, &RuntimeError{Message: fmt.Sprintf("random.int failed: %v", err)}
		}
		return new(big.Int).Add(lower, offset).Int64(), nil
	}})
	i.defineBuiltin("random.float", &BuiltinFunction{Name: "random.float", Fn: func(args []any) (any, error) {
		min := 0.0
		max := 1.0
		if len(args) == 1 {
			value, ok := numericFloat(args[0])
			if !ok {
				return nil, &RuntimeError{Message: "random.float maximum must be numeric"}
			}
			max = value
			if max < min {
				return nil, &RuntimeError{Message: "random.float range must be ordered"}
			}
		} else if len(args) == 2 {
			minValue, minOK := numericFloat(args[0])
			maxValue, maxOK := numericFloat(args[1])
			if !minOK || !maxOK || minValue > maxValue {
				return nil, &RuntimeError{Message: "random.float expects an ordered numeric range"}
			}
			if easeTypeName(args[0]) != easeTypeName(args[1]) {
				return nil, &RuntimeError{Message: "random.float bounds must have the same numeric type"}
			}
			min, max = minValue, maxValue
		} else if len(args) != 0 {
			return nil, &RuntimeError{Message: "random.float expects zero to two arguments"}
		}
		sample, err := rand.Int(rand.Reader, big.NewInt(1<<53))
		if err != nil {
			return nil, &RuntimeError{Message: fmt.Sprintf("random.float failed: %v", err)}
		}
		unit := float64(sample.Int64()) / float64(1<<53)
		return min + (max-min)*unit, nil
	}})
	i.defineBuiltin("random.choice", &BuiltinFunction{Name: "random.choice", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "random.choice expects a list"}
		}
		items, ok := toSlice(args[0])
		if !ok || len(items) == 0 {
			return nil, &RuntimeError{Message: "random.choice expects a non-empty list"}
		}
		index, err := rand.Int(rand.Reader, big.NewInt(int64(len(items))))
		if err != nil {
			return nil, &RuntimeError{Message: fmt.Sprintf("random.choice failed: %v", err)}
		}
		return items[index.Int64()], nil
	}})
	i.defineBuiltin("file.read", &BuiltinFunction{Name: "file.read", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "file.read expects a path"}
		}
		path, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "file.read path must be text"}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, &RuntimeError{Message: err.Error()}
		}
		return string(data), nil
	}})
	i.defineBuiltin("file.write", &BuiltinFunction{Name: "file.write", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "file.write expects a path and text"}
		}
		path, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "file.write path must be text"}
		}
		data := formatValue(args[1])
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			return nil, &RuntimeError{Message: err.Error()}
		}
		return nil, nil
	}})
	i.defineBuiltin("file.append", &BuiltinFunction{Name: "file.append", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "file.append expects a path and text"}
		}
		path, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "file.append path must be text"}
		}
		file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return nil, &RuntimeError{Message: err.Error()}
		}
		defer file.Close()
		if _, err := file.WriteString(formatValue(args[1])); err != nil {
			return nil, &RuntimeError{Message: err.Error()}
		}
		return nil, nil
	}})
	i.defineBuiltin("file.exists", &BuiltinFunction{Name: "file.exists", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "file.exists expects a path"}
		}
		path, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "file.exists path must be text"}
		}
		_, err := os.Stat(path)
		return err == nil, nil
	}})
	i.defineBuiltin("time.now", &BuiltinFunction{Name: "time.now", Fn: func(args []any) (any, error) {
		if len(args) != 0 {
			return nil, &RuntimeError{Message: "time.now expects no arguments"}
		}
		return time.Now().Format(time.RFC3339), nil
	}})
	i.defineBuiltin("time.timestamp", &BuiltinFunction{Name: "time.timestamp", Fn: func(args []any) (any, error) {
		if len(args) != 0 {
			return nil, &RuntimeError{Message: "time.timestamp expects no arguments"}
		}
		return time.Now().Unix(), nil
	}})
	i.defineBuiltin("time.sleep", &BuiltinFunction{Name: "time.sleep", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "time.sleep expects seconds"}
		}
		seconds, ok := numericFloat(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "time.sleep expects a number"}
		}
		time.Sleep(time.Duration(seconds * float64(time.Second)))
		return nil, nil
	}})
	i.defineBuiltin("Terminal.write", &BuiltinFunction{Name: "Terminal.write", Fn: func(args []any) (any, error) {
		fmt.Fprintln(i.Writer, formatValues(args))
		return nil, nil
	}})
	i.defineBuiltin("str", &BuiltinFunction{Name: "str", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "str expects one value"}
		}
		return formatValue(args[0]), nil
	}})
	i.defineBuiltin("int", &BuiltinFunction{Name: "int", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "int expects one value"}
		}
		switch value := args[0].(type) {
		case int:
			return int64(value), nil
		case int32:
			return int64(value), nil
		case int64:
			return value, nil
		case string:
			parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil {
				return nil, &RuntimeError{Message: fmt.Sprintf("cannot convert %q to int", value)}
			}
			return parsed, nil
		default:
			if n, ok := numericFloat(value); ok && n >= math.MinInt64 && n < 9223372036854775808.0 {
				return int64(n), nil
			}
			return nil, &RuntimeError{Message: "int expects a numeric value or integer text"}
		}
	}})
	i.defineBuiltin("int.ask", &BuiltinFunction{Name: "int.ask", Fn: func(args []any) (any, error) {
		prompt, err := typedAskPrompt(args, "int.ask")
		if err != nil {
			return nil, err
		}
		fmt.Fprint(i.Writer, prompt)
		text, err := i.readInputLine()
		if err != nil {
			return nil, err
		}
		value, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, &RuntimeError{Message: fmt.Sprintf("int.ask could not parse %q as an integer", text)}
		}
		return value, nil
	}})
	i.defineBuiltin("str.ask", &BuiltinFunction{Name: "str.ask", Fn: func(args []any) (any, error) {
		prompt, err := typedAskPrompt(args, "str.ask")
		if err != nil {
			return nil, err
		}
		fmt.Fprint(i.Writer, prompt)
		return i.readInputLine()
	}})
	i.defineBuiltin("float", &BuiltinFunction{Name: "float", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "float expects one value"}
		}
		switch value := args[0].(type) {
		case string:
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				return nil, &RuntimeError{Message: fmt.Sprintf("cannot convert %q to float", value)}
			}
			return parsed, nil
		default:
			if n, ok := numericFloat(value); ok {
				return n, nil
			}
			return nil, &RuntimeError{Message: "float expects a numeric value or numeric text"}
		}
	}})
	i.defineBuiltin("bool", &BuiltinFunction{Name: "bool", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "bool expects one value"}
		}
		value, ok := args[0].(bool)
		if !ok {
			return nil, &RuntimeError{Message: "bool expects a bool value"}
		}
		return value, nil
	}})
	i.defineBuiltin("len", &BuiltinFunction{Name: "len", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "len expects one value"}
		}
		switch value := args[0].(type) {
		case string:
			return int64(len([]rune(value))), nil
		case map[string]any:
			return int64(len(value)), nil
		default:
			items, ok := toSlice(value)
			if ok {
				return int64(len(items)), nil
			}
			return nil, &RuntimeError{Message: "len expects text, a list, or a map"}
		}
	}})
	i.defineBuiltin("type", &BuiltinFunction{Name: "type", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "type expects one value"}
		}
		return easeTypeName(args[0]), nil
	}})
	i.defineBuiltin("abs", &BuiltinFunction{Name: "abs", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "abs expects one number"}
		}
		n, ok := numericFloat(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "abs expects a number"}
		}
		n = math.Abs(n)
		if integer, ok := numericInt(args[0]); ok {
			if integer >= 0 {
				return integer, nil
			}
			if integer == math.MinInt64 {
				return n, nil
			}
			return -integer, nil
		}
		return n, nil
	}})
	i.defineBuiltin("min", &BuiltinFunction{Name: "min", Fn: aggregateNumberFunction("min")})
	i.defineBuiltin("max", &BuiltinFunction{Name: "max", Fn: aggregateNumberFunction("max")})
	i.defineBuiltin("sum", &BuiltinFunction{Name: "sum", Fn: func(args []any) (any, error) {
		items, err := aggregateItems(args)
		if err != nil {
			return nil, err
		}
		total := int64(0)
		allInts := true
		floatTotal := 0.0
		for _, item := range items {
			n, ok := numericFloat(item)
			if !ok {
				return nil, &RuntimeError{Message: "sum expects numeric values"}
			}
			if easeTypeName(item) != easeTypeName(items[0]) {
				return nil, &RuntimeError{Message: "sum expects values of one numeric type"}
			}
			floatTotal += n
			if integer, isInt := numericInt(item); isInt {
				total += integer
			} else {
				allInts = false
			}
		}
		if allInts {
			return total, nil
		}
		return floatTotal, nil
	}})
	i.defineBuiltin("text.upper", &BuiltinFunction{Name: "text.upper", Fn: func(args []any) (any, error) {
		return textTransform(args, strings.ToUpper)
	}})
	i.defineBuiltin("text.lower", &BuiltinFunction{Name: "text.lower", Fn: func(args []any) (any, error) {
		return textTransform(args, strings.ToLower)
	}})
	i.defineBuiltin("text.trim", &BuiltinFunction{Name: "text.trim", Fn: func(args []any) (any, error) {
		return textTransform(args, strings.TrimSpace)
	}})
	i.defineBuiltin("text.replace", &BuiltinFunction{Name: "text.replace", Fn: func(args []any) (any, error) {
		if len(args) != 3 {
			return nil, &RuntimeError{Message: "text.replace expects text, old text, and new text"}
		}
		text, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.replace expects text"}
		}
		old, ok := args[1].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.replace old value must be text"}
		}
		replacement, ok := args[2].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.replace new value must be text"}
		}
		return strings.ReplaceAll(text, old, replacement), nil
	}})
	i.defineBuiltin("text.contains", &BuiltinFunction{Name: "text.contains", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "text.contains expects text and a substring"}
		}
		text, textOK := args[0].(string)
		substring, substringOK := args[1].(string)
		if !textOK || !substringOK {
			return nil, &RuntimeError{Message: "text.contains expects text values"}
		}
		return strings.Contains(text, substring), nil
	}})
	i.defineBuiltin("text.starts_with", &BuiltinFunction{Name: "text.starts_with", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "text.starts_with expects text and a prefix"}
		}
		text, textOK := args[0].(string)
		prefix, prefixOK := args[1].(string)
		if !textOK || !prefixOK {
			return nil, &RuntimeError{Message: "text.starts_with expects text values"}
		}
		return strings.HasPrefix(text, prefix), nil
	}})
	i.defineBuiltin("text.ends_with", &BuiltinFunction{Name: "text.ends_with", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "text.ends_with expects text and a suffix"}
		}
		text, textOK := args[0].(string)
		suffix, suffixOK := args[1].(string)
		if !textOK || !suffixOK {
			return nil, &RuntimeError{Message: "text.ends_with expects text values"}
		}
		return strings.HasSuffix(text, suffix), nil
	}})
	i.defineBuiltin("text.join", &BuiltinFunction{Name: "text.join", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "text.join expects a separator and a list"}
		}
		separator, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.join separator must be text"}
		}
		items, ok := toSlice(args[1])
		if !ok {
			return nil, &RuntimeError{Message: "text.join expects a list"}
		}
		parts := make([]string, len(items))
		for n, item := range items {
			parts[n] = formatValue(item)
		}
		return strings.Join(parts, separator), nil
	}})
	i.defineBuiltin("math.sqrt", &BuiltinFunction{Name: "math.sqrt", Fn: unaryMathFunction("sqrt")})
	i.defineBuiltin("math.floor", &BuiltinFunction{Name: "math.floor", Fn: unaryMathFunction("floor")})
	i.defineBuiltin("math.ceil", &BuiltinFunction{Name: "math.ceil", Fn: unaryMathFunction("ceil")})
	i.defineBuiltin("math.abs", &BuiltinFunction{Name: "math.abs", Fn: unaryMathFunction("abs")})
	i.defineBuiltin("math.pow", &BuiltinFunction{Name: "math.pow", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "math.pow expects base and exponent"}
		}
		base, baseOK := numericFloat(args[0])
		exponent, exponentOK := numericFloat(args[1])
		if !baseOK || !exponentOK {
			return nil, &RuntimeError{Message: "math.pow expects numeric values"}
		}
		return math.Pow(base, exponent), nil
	}})
	i.defineBuiltin("list.append", &BuiltinFunction{Name: "list.append", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "list.append expects a list and value"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.append expects a list"}
		}
		items = append([]any(nil), items...)
		items = append(items, args[1])
		return items, nil
	}})
	i.defineBuiltin("list.pop", &BuiltinFunction{Name: "list.pop", Fn: func(args []any) (any, error) {
		if len(args) < 1 || len(args) > 2 {
			return nil, &RuntimeError{Message: "list.pop expects a list and optional index"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.pop expects a list"}
		}
		index := int64(len(items) - 1)
		if len(args) == 2 {
			index, ok = numericInt(args[1])
			if !ok {
				return nil, &RuntimeError{Message: "list.pop index must be an integer"}
			}
		}
		if len(items) == 0 || index < 0 || index >= int64(len(items)) {
			return nil, &RuntimeError{Message: "list.pop index out of bounds"}
		}
		return items[index], nil
	}})
	i.defineBuiltin("list.contains", &BuiltinFunction{Name: "list.contains", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "list.contains expects a list and value"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.contains expects a list"}
		}
		for _, item := range items {
			if reflect.DeepEqual(item, args[1]) {
				return true, nil
			}
		}
		return false, nil
	}})
	i.defineBuiltin("list.reverse", &BuiltinFunction{Name: "list.reverse", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "list.reverse expects a list"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.reverse expects a list"}
		}
		result := make([]any, len(items))
		for n := range items {
			result[n] = items[len(items)-1-n]
		}
		return result, nil
	}})
	i.defineBuiltin("list.slice", &BuiltinFunction{Name: "list.slice", Fn: func(args []any) (any, error) {
		if len(args) < 2 || len(args) > 3 {
			return nil, &RuntimeError{Message: "list.slice expects a list, start, and optional end"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.slice expects a list"}
		}
		start, ok := numericInt(args[1])
		if !ok {
			return nil, &RuntimeError{Message: "list.slice start must be an integer"}
		}
		end := int64(len(items))
		if len(args) == 3 {
			end, ok = numericInt(args[2])
			if !ok {
				return nil, &RuntimeError{Message: "list.slice end must be an integer"}
			}
		}
		length := int64(len(items))
		if start < 0 {
			start += length
		}
		if end < 0 {
			end += length
		}
		if start < 0 || end < start || end > length || start > length {
			return nil, &RuntimeError{Message: "list.slice indices out of bounds"}
		}
		result := make([]any, end-start)
		copy(result, items[start:end])
		return result, nil
	}})
	i.defineBuiltin("list.sort", &BuiltinFunction{Name: "list.sort", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "list.sort expects one list"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.sort expects a list"}
		}
		result := append([]any(nil), items...)
		if len(result) == 0 {
			return result, nil
		}
		typeName := easeTypeName(result[0])
		if typeName != "int" && typeName != "float" && typeName != "text" {
			return nil, &RuntimeError{Message: "list.sort supports only int, float, or text values"}
		}
		for _, item := range result[1:] {
			if easeTypeName(item) != typeName {
				return nil, &RuntimeError{Message: "list.sort requires items of one type"}
			}
		}
		switch typeName {
		case "int":
			sort.SliceStable(result, func(a, b int) bool {
				left, _ := numericInt(result[a])
				right, _ := numericInt(result[b])
				return left < right
			})
		case "float":
			sort.SliceStable(result, func(a, b int) bool {
				left, _ := numericFloat(result[a])
				right, _ := numericFloat(result[b])
				return left < right
			})
		case "text":
			sort.SliceStable(result, func(a, b int) bool {
				return result[a].(string) < result[b].(string)
			})
		default:
			return nil, &RuntimeError{Message: "list.sort supports only int, float, or text values"}
		}
		return result, nil
	}})
	i.defineBuiltin("list.unique", &BuiltinFunction{Name: "list.unique", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "list.unique expects one list"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.unique expects a list"}
		}
		result := make([]any, 0, len(items))
		for _, item := range items {
			seen := false
			for _, existing := range result {
				if reflect.DeepEqual(existing, item) {
					seen = true
					break
				}
			}
			if !seen {
				result = append(result, item)
			}
		}
		return result, nil
	}})
	i.defineBuiltin("map.keys", &BuiltinFunction{Name: "map.keys", Fn: mapKeysOrValues("keys")})
	i.defineBuiltin("map.values", &BuiltinFunction{Name: "map.values", Fn: mapKeysOrValues("values")})
	i.defineBuiltin("map.get", &BuiltinFunction{Name: "map.get", Fn: func(args []any) (any, error) {
		if len(args) < 2 || len(args) > 3 {
			return nil, &RuntimeError{Message: "map.get expects a map, key, and optional default"}
		}
		mapping, ok := args[0].(map[string]any)
		if !ok {
			return nil, &RuntimeError{Message: "map.get expects a map"}
		}
		key, ok := args[1].(string)
		if !ok {
			return nil, &RuntimeError{Message: "map key must be text"}
		}
		if value, found := mapping[key]; found {
			return value, nil
		}
		if len(args) == 3 {
			return args[2], nil
		}
		return nil, &RuntimeError{Message: fmt.Sprintf("unknown key %q", key)}
	}})
	i.defineBuiltin("map.has", &BuiltinFunction{Name: "map.has", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "map.has expects a map and key"}
		}
		mapping, ok := args[0].(map[string]any)
		if !ok {
			return nil, &RuntimeError{Message: "map.has expects a map"}
		}
		key, ok := args[1].(string)
		if !ok {
			return nil, &RuntimeError{Message: "map key must be text"}
		}
		_, exists := mapping[key]
		return exists, nil
	}})
	i.defineBuiltin("map.set", &BuiltinFunction{Name: "map.set", Fn: func(args []any) (any, error) {
		if len(args) != 3 {
			return nil, &RuntimeError{Message: "map.set expects a map, key, and value"}
		}
		mapping, ok := args[0].(map[string]any)
		if !ok {
			return nil, &RuntimeError{Message: "map.set expects a map"}
		}
		key, ok := args[1].(string)
		if !ok {
			return nil, &RuntimeError{Message: "map key must be text"}
		}
		result := make(map[string]any, len(mapping)+1)
		for existingKey, value := range mapping {
			result[existingKey] = value
		}
		result[key] = args[2]
		return result, nil
	}})
	i.defineBuiltin("map.remove", &BuiltinFunction{Name: "map.remove", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "map.remove expects a map and key"}
		}
		mapping, ok := args[0].(map[string]any)
		if !ok {
			return nil, &RuntimeError{Message: "map.remove expects a map"}
		}
		key, ok := args[1].(string)
		if !ok {
			return nil, &RuntimeError{Message: "map key must be text"}
		}
		result := make(map[string]any, len(mapping))
		for existingKey, value := range mapping {
			if existingKey != key {
				result[existingKey] = value
			}
		}
		return result, nil
	}})
	i.defineBuiltin("reduce", &BuiltinFunction{Name: "reduce", Fn: func(args []any) (any, error) {
		if len(args) < 2 || len(args) > 3 {
			return nil, &RuntimeError{Message: "reduce expects a list, reducer function, and optional initial value"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "reduce expects a list"}
		}
		reducer, ok := args[1].(callable)
		if !ok {
			return nil, &RuntimeError{Message: "reduce function must be callable"}
		}
		var acc any
		startIndex := 0
		if len(args) == 3 {
			acc = args[2]
		} else {
			if len(items) == 0 {
				return nil, &RuntimeError{Message: "reduce of an empty list without an initial value is undefined"}
			}
			acc = items[0]
			startIndex = 1
		}
		for n := startIndex; n < len(items); n++ {
			next, err := reducer.Call([]any{acc, items[n]})
			if err != nil {
				return nil, err
			}
			acc = next
		}
		return acc, nil
	}})
	i.defineBuiltin("any", &BuiltinFunction{Name: "any", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "any expects a list and predicate"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "any expects a list"}
		}
		predicate, ok := args[1].(callable)
		if !ok {
			return nil, &RuntimeError{Message: "any predicate must be callable"}
		}
		for _, item := range items {
			matched, err := predicate.Call([]any{item})
			if err != nil {
				return nil, err
			}
			matchedBool, ok := matched.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "any predicate must return bool"}
			}
			if matchedBool {
				return true, nil
			}
		}
		return false, nil
	}})
	i.defineBuiltin("all", &BuiltinFunction{Name: "all", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "all expects a list and predicate"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "all expects a list"}
		}
		predicate, ok := args[1].(callable)
		if !ok {
			return nil, &RuntimeError{Message: "all predicate must be callable"}
		}
		for _, item := range items {
			matched, err := predicate.Call([]any{item})
			if err != nil {
				return nil, err
			}
			matchedBool, ok := matched.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "all predicate must return bool"}
			}
			if !matchedBool {
				return false, nil
			}
		}
		return true, nil
	}})
	i.defineBuiltin("find", &BuiltinFunction{Name: "find", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "find expects a list and predicate"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "find expects a list"}
		}
		predicate, ok := args[1].(callable)
		if !ok {
			return nil, &RuntimeError{Message: "find predicate must be callable"}
		}
		for _, item := range items {
			matched, err := predicate.Call([]any{item})
			if err != nil {
				return nil, err
			}
			matchedBool, ok := matched.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "find predicate must return bool"}
			}
			if matchedBool {
				return item, nil
			}
		}
		return nil, nil
	}})
	i.defineBuiltin("zip", &BuiltinFunction{Name: "zip", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "zip expects two lists"}
		}
		left, leftOK := toSlice(args[0])
		right, rightOK := toSlice(args[1])
		if !leftOK || !rightOK {
			return nil, &RuntimeError{Message: "zip expects list arguments"}
		}
		limit := len(left)
		if len(right) < limit {
			limit = len(right)
		}
		result := make([]any, limit)
		for n := 0; n < limit; n++ {
			result[n] = []any{left[n], right[n]}
		}
		return result, nil
	}})
	i.defineBuiltin("enumerate", &BuiltinFunction{Name: "enumerate", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "enumerate expects a list"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "enumerate expects a list"}
		}
		result := make([]any, len(items))
		for n, item := range items {
			result[n] = []any{int64(n), item}
		}
		return result, nil
	}})
	i.defineBuiltin("text.format", &BuiltinFunction{Name: "text.format", Fn: func(args []any) (any, error) {
		if len(args) < 1 {
			return nil, &RuntimeError{Message: "text.format expects a template and values"}
		}
		template, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.format template must be text"}
		}
		var out strings.Builder
		argIdx := 1
		for pos := 0; pos < len(template); {
			if pos+1 < len(template) && template[pos] == '{' && template[pos+1] == '}' {
				if argIdx >= len(args) {
					return nil, &RuntimeError{Message: "text.format has more placeholders than arguments"}
				}
				out.WriteString(formatValue(args[argIdx]))
				argIdx++
				pos += 2
				continue
			}
			if pos+1 < len(template) && template[pos] == '{' && template[pos+1] == '{' {
				out.WriteByte('{')
				pos += 2
				continue
			}
			if pos+1 < len(template) && template[pos] == '}' && template[pos+1] == '}' {
				out.WriteByte('}')
				pos += 2
				continue
			}
			out.WriteByte(template[pos])
			pos++
		}
		if argIdx != len(args) {
			return nil, &RuntimeError{Message: "text.format received unused arguments"}
		}
		return out.String(), nil
	}})
	i.defineBuiltin("text.slice", &BuiltinFunction{Name: "text.slice", Fn: func(args []any) (any, error) {
		if len(args) < 2 || len(args) > 3 {
			return nil, &RuntimeError{Message: "text.slice expects text, start, and optional end"}
		}
		text, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.slice expects text"}
		}
		start, ok := numericInt(args[1])
		if !ok {
			return nil, &RuntimeError{Message: "text.slice start must be an integer"}
		}
		runes := []rune(text)
		length := int64(len(runes))
		end := length
		if len(args) == 3 {
			end, ok = numericInt(args[2])
			if !ok {
				return nil, &RuntimeError{Message: "text.slice end must be an integer"}
			}
		}
		if start < 0 {
			start += length
		}
		if end < 0 {
			end += length
		}
		if start < 0 || end < start || end > length || start > length {
			return nil, &RuntimeError{Message: "text.slice indices out of bounds"}
		}
		return string(runes[start:end]), nil
	}})
	i.defineBuiltin("text.index_of", &BuiltinFunction{Name: "text.index_of", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "text.index_of expects text and a substring"}
		}
		text, textOK := args[0].(string)
		part, partOK := args[1].(string)
		if !textOK || !partOK {
			return nil, &RuntimeError{Message: "text.index_of expects text values"}
		}
		byteIdx := strings.Index(text, part)
		if byteIdx < 0 {
			return int64(-1), nil
		}
		return int64(len([]rune(text[:byteIdx]))), nil
	}})
	i.defineBuiltin("text.lines", &BuiltinFunction{Name: "text.lines", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "text.lines expects text"}
		}
		text, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "text.lines expects text"}
		}
		normalized := strings.ReplaceAll(text, "\r\n", "\n")
		parts := strings.Split(normalized, "\n")
		result := make([]any, len(parts))
		for n, part := range parts {
			result[n] = part
		}
		return result, nil
	}})
	i.defineBuiltin("float.ask", &BuiltinFunction{Name: "float.ask", Fn: func(args []any) (any, error) {
		prompt, err := typedAskPrompt(args, "float.ask")
		if err != nil {
			return nil, err
		}
		fmt.Fprint(i.Writer, prompt)
		text, err := i.readInputLine()
		if err != nil {
			return nil, err
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return nil, &RuntimeError{Message: fmt.Sprintf("float.ask could not parse %q as a float", text)}
		}
		return value, nil
	}})
	i.defineBuiltin("bool.ask", &BuiltinFunction{Name: "bool.ask", Fn: func(args []any) (any, error) {
		prompt, err := typedAskPrompt(args, "bool.ask")
		if err != nil {
			return nil, err
		}
		fmt.Fprint(i.Writer, prompt)
		text, err := i.readInputLine()
		if err != nil {
			return nil, err
		}
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "true", "yes", "y", "1":
			return true, nil
		case "false", "no", "n", "0":
			return false, nil
		default:
			return nil, &RuntimeError{Message: fmt.Sprintf("bool.ask could not parse %q as a bool", text)}
		}
	}})
	i.defineBuiltin("list.insert", &BuiltinFunction{Name: "list.insert", Fn: func(args []any) (any, error) {
		if len(args) != 3 {
			return nil, &RuntimeError{Message: "list.insert expects a list, index, and value"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.insert expects a list"}
		}
		index, ok := numericInt(args[1])
		if !ok {
			return nil, &RuntimeError{Message: "list.insert index must be an integer"}
		}
		length := int64(len(items))
		if index < 0 {
			index += length
		}
		if index < 0 || index > length {
			return nil, &RuntimeError{Message: "list.insert index out of bounds"}
		}
		result := make([]any, 0, len(items)+1)
		result = append(result, items[:index]...)
		result = append(result, args[2])
		result = append(result, items[index:]...)
		return result, nil
	}})
	i.defineBuiltin("list.remove_at", &BuiltinFunction{Name: "list.remove_at", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "list.remove_at expects a list and index"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.remove_at expects a list"}
		}
		index, ok := numericInt(args[1])
		if !ok {
			return nil, &RuntimeError{Message: "list.remove_at index must be an integer"}
		}
		length := int64(len(items))
		if index < 0 {
			index += length
		}
		if index < 0 || index >= length {
			return nil, &RuntimeError{Message: "list.remove_at index out of bounds"}
		}
		result := make([]any, 0, len(items)-1)
		result = append(result, items[:index]...)
		result = append(result, items[index+1:]...)
		return result, nil
	}})
	i.defineBuiltin("list.index_of", &BuiltinFunction{Name: "list.index_of", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "list.index_of expects a list and value"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.index_of expects a list"}
		}
		targetType := easeTypeName(args[1])
		for n, item := range items {
			if easeTypeName(item) == targetType && reflect.DeepEqual(item, args[1]) {
				return int64(n), nil
			}
		}
		return int64(-1), nil
	}})
	i.defineBuiltin("list.flatten", &BuiltinFunction{Name: "list.flatten", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "list.flatten expects a list"}
		}
		items, ok := toSlice(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "list.flatten expects a list"}
		}
		result := make([]any, 0, len(items))
		for _, item := range items {
			if easeTypeName(item) == "list" {
				if nested, isList := toSlice(item); isList {
					result = append(result, nested...)
					continue
				}
			}
			result = append(result, item)
		}
		return result, nil
	}})
	i.defineBuiltin("map.merge", &BuiltinFunction{Name: "map.merge", Fn: func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, &RuntimeError{Message: "map.merge expects two maps"}
		}
		left, leftOK := args[0].(map[string]any)
		right, rightOK := args[1].(map[string]any)
		if !leftOK || !rightOK {
			return nil, &RuntimeError{Message: "map.merge expects map arguments"}
		}
		result := make(map[string]any, len(left)+len(right))
		for key, value := range left {
			result[key] = value
		}
		for key, value := range right {
			result[key] = value
		}
		return result, nil
	}})
	i.defineBuiltin("map.entries", &BuiltinFunction{Name: "map.entries", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "map.entries expects a map"}
		}
		mapping, ok := args[0].(map[string]any)
		if !ok {
			return nil, &RuntimeError{Message: "map.entries expects a map"}
		}
		keys := make([]string, 0, len(mapping))
		for key := range mapping {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		result := make([]any, len(keys))
		for n, key := range keys {
			result[n] = []any{key, mapping[key]}
		}
		return result, nil
	}})
	i.defineBuiltin("math.clamp", &BuiltinFunction{Name: "math.clamp", Fn: func(args []any) (any, error) {
		if len(args) != 3 {
			return nil, &RuntimeError{Message: "math.clamp expects value, min, and max"}
		}
		t := easeTypeName(args[0])
		if (t != "int" && t != "float") || easeTypeName(args[1]) != t || easeTypeName(args[2]) != t {
			return nil, &RuntimeError{Message: "math.clamp expects three numbers of the same numeric type"}
		}
		if t == "int" {
			v, _ := numericInt(args[0])
			low, _ := numericInt(args[1])
			high, _ := numericInt(args[2])
			if low > high {
				return nil, &RuntimeError{Message: "math.clamp min cannot exceed max"}
			}
			if v < low {
				return low, nil
			}
			if v > high {
				return high, nil
			}
			return v, nil
		}
		v, _ := numericFloat(args[0])
		low, _ := numericFloat(args[1])
		high, _ := numericFloat(args[2])
		if low > high {
			return nil, &RuntimeError{Message: "math.clamp min cannot exceed max"}
		}
		if v < low {
			return low, nil
		}
		if v > high {
			return high, nil
		}
		return v, nil
	}})
	i.defineBuiltin("file.read_lines", &BuiltinFunction{Name: "file.read_lines", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "file.read_lines expects a path"}
		}
		path, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "file.read_lines path must be text"}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, &RuntimeError{Message: err.Error()}
		}
		normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
		parts := strings.Split(normalized, "\n")
		result := make([]any, len(parts))
		for n, part := range parts {
			result[n] = part
		}
		return result, nil
	}})
	i.defineBuiltin("file.delete", &BuiltinFunction{Name: "file.delete", Fn: func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "file.delete expects a path"}
		}
		path, ok := args[0].(string)
		if !ok {
			return nil, &RuntimeError{Message: "file.delete path must be text"}
		}
		if err := os.Remove(path); err != nil {
			return nil, &RuntimeError{Message: err.Error()}
		}
		return nil, nil
	}})
	i.defineBuiltin("cli.args", &BuiltinFunction{Name: "cli.args", Fn: func(args []any) (any, error) {
		if len(args) != 0 {
			return nil, &RuntimeError{Message: "cli.args expects no arguments"}
		}
		if len(os.Args) <= 1 {
			return []any{}, nil
		}
		result := make([]any, len(os.Args)-1)
		for n, arg := range os.Args[1:] {
			result[n] = arg
		}
		return result, nil
	}})
}

func (i *Interpreter) defineBuiltin(name string, builtin *BuiltinFunction) {
	parts := strings.Split(name, ".")
	if len(parts) == 1 {
		i.Globals.Define(name, builtin)
		return
	}
	namespace := parts[0]
	value, ok := i.Globals.Get(namespace)
	var members map[string]any
	switch namespaceValue := value.(type) {
	case map[string]any:
		members = namespaceValue
	case *BuiltinNamespace:
		members = namespaceValue.Members
	case *BuiltinFunction:
		members = make(map[string]any)
		i.Globals.Set(namespace, &BuiltinNamespace{Name: namespace, Callable: namespaceValue, Members: members})
	case callable:
		members = make(map[string]any)
		i.Globals.Set(namespace, &BuiltinNamespace{Name: namespace, Callable: namespaceValue, Members: members})
	default:
		if ok {
			panic(fmt.Sprintf("built-in namespace %q conflicts with an existing value", namespace))
		}
		members = make(map[string]any)
		i.Globals.Define(namespace, members)
	}
	members[strings.Join(parts[1:], ".")] = builtin
}

func typedAskPrompt(args []any, name string) (string, error) {
	if len(args) != 1 {
		return "", &RuntimeError{Message: name + " expects one text prompt"}
	}
	prompt, ok := args[0].(string)
	if !ok {
		return "", &RuntimeError{Message: name + " prompt must be text"}
	}
	return prompt, nil
}

func (i *Interpreter) readInputLine() (string, error) {
	text, err := i.bufReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	text = strings.TrimSuffix(text, "\n")
	text = strings.TrimSuffix(text, "\r")
	return text, nil
}

func textTransform(args []any, transform func(string) string) (any, error) {
	if len(args) != 1 {
		return nil, &RuntimeError{Message: "text transform expects one text value"}
	}
	text, ok := args[0].(string)
	if !ok {
		return nil, &RuntimeError{Message: "text transform expects text"}
	}
	return transform(text), nil
}

func unaryMathFunction(operation string) func([]any) (any, error) {
	return func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "math." + operation + " expects one number"}
		}
		n, ok := numericFloat(args[0])
		if !ok {
			return nil, &RuntimeError{Message: "math." + operation + " expects a number"}
		}
		switch operation {
		case "sqrt":
			if n < 0 {
				return nil, &RuntimeError{Message: "math.sqrt expects a non-negative number"}
			}
			return math.Sqrt(n), nil
		case "floor":
			return math.Floor(n), nil
		case "ceil":
			return math.Ceil(n), nil
		case "abs":
			return math.Abs(n), nil
		default:
			return nil, &RuntimeError{Message: "unknown math operation"}
		}
	}
}

func mapKeysOrValues(mode string) func([]any) (any, error) {
	return func(args []any) (any, error) {
		if len(args) != 1 {
			return nil, &RuntimeError{Message: "map." + mode + " expects a map"}
		}
		mapping, ok := args[0].(map[string]any)
		if !ok {
			return nil, &RuntimeError{Message: "map." + mode + " expects a map"}
		}
		keys := make([]string, 0, len(mapping))
		for key := range mapping {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		result := make([]any, len(keys))
		for n, key := range keys {
			if mode == "keys" {
				result[n] = key
			} else {
				result[n] = mapping[key]
			}
		}
		return result, nil
	}
}

func easeTypeName(value any) string {
	switch value.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case int, int32, int64:
		return "int"
	case float32, float64:
		return "float"
	case string:
		return "text"
	case []any, []string, []int64:
		return "list"
	case map[string]any:
		return "map"
	case callable:
		return "function"
	default:
		rv := reflect.ValueOf(value)
		if rv.IsValid() && (rv.Kind() == reflect.Array || rv.Kind() == reflect.Slice) {
			return "list"
		}
		return "object"
	}
}

func aggregateItems(args []any) ([]any, error) {
	if len(args) == 1 {
		if items, ok := toSlice(args[0]); ok {
			return items, nil
		}
	}
	return args, nil
}

func aggregateNumberFunction(mode string) func([]any) (any, error) {
	return func(args []any) (any, error) {
		items, err := aggregateItems(args)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, &RuntimeError{Message: mode + " expects at least one number"}
		}
		allInts := true
		var intResult int64
		var floatResult float64
		for n, item := range items {
			f, ok := numericFloat(item)
			if !ok {
				return nil, &RuntimeError{Message: mode + " expects numeric values"}
			}
			if easeTypeName(item) != easeTypeName(items[0]) {
				return nil, &RuntimeError{Message: mode + " expects values of one numeric type"}
			}
			integer, isInt := numericInt(item)
			if !isInt {
				allInts = false
			}
			if n == 0 {
				intResult = integer
				floatResult = f
			} else {
				if mode == "min" {
					if f < floatResult {
						floatResult = f
						intResult = integer
					}
				} else if f > floatResult {
					floatResult = f
					intResult = integer
				}
			}
		}
		if allInts {
			return intResult, nil
		}
		return floatResult, nil
	}
}

type callable interface {
	Call(args []any) (any, error)
}

func (f *BuiltinFunction) Call(args []any) (any, error) {
	if f.Fn == nil {
		return nil, &RuntimeError{Message: "built-in namespace cannot be called"}
	}
	return f.Fn(args)
}

func (n *BuiltinNamespace) Call(args []any) (any, error) {
	if n.Callable == nil {
		return nil, &RuntimeError{Message: "namespace " + n.Name + " is not callable"}
	}
	return n.Callable.Call(args)
}

func (f *Function) Call(args []any) (any, error) {
	if len(args) != len(f.Params) {
		return nil, &RuntimeError{Message: fmt.Sprintf("function %s expects %d arguments, got %d", f.Name, len(f.Params), len(args))}
	}
	env := NewEnvironment(f.Closure)
	for n, param := range f.Params {
		env.Define(param, args[n])
	}
	value, err := f.Interpreter.executeBlock(f.Body, env)
	if err != nil {
		return nil, err
	}
	if returnValue, ok := value.(*ReturnValue); ok {
		return returnValue.Value, nil
	}
	return value, nil
}

func (f *LambdaFunction) Call(args []any) (any, error) {
	if len(args) != len(f.Params) {
		return nil, &RuntimeError{Message: fmt.Sprintf("lambda expects %d arguments, got %d", len(f.Params), len(args))}
	}
	env := NewEnvironment(f.Closure)
	for n, param := range f.Params {
		env.Define(param, args[n])
	}
	return f.Interpreter.evaluate(f.Body, env)
}

func (i *Interpreter) executeBlock(statements []Statement, env *Environment) (any, error) {
	for _, stmt := range statements {
		result, err := i.executeStatement(stmt, env)
		if err != nil {
			return nil, withRuntimePosition(err, stmt)
		}
		if result != nil {
			switch result.(type) {
			case *ReturnValue, BreakValue:
				return result, nil
			}
		}
	}
	return nil, nil
}

func withRuntimePosition(err error, node Statement) error {
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) {
		runtimeErr = &RuntimeError{Message: err.Error()}
	}
	if runtimeErr.Line == 0 {
		pos := node.(PositionSetter).GetPosition()
		runtimeErr.Line = pos.Line
		runtimeErr.Column = pos.Column
	}
	return runtimeErr
}

func (i *Interpreter) executeStatement(stmt Statement, env *Environment) (any, error) {
	switch s := stmt.(type) {
	case *ExprStatement:
		return i.evaluate(s.Expr, env)
	case *AssignStatement:
		value, err := i.evaluate(s.Value, env)
		if err != nil {
			return nil, err
		}
		if !env.Set(s.Name, value) {
			env.Define(s.Name, value)
		}
		return nil, nil
	case *OutputStatement:
		values := make([]any, len(s.Values))
		for n, expr := range s.Values {
			value, err := i.evaluate(expr, env)
			if err != nil {
				return nil, err
			}
			values[n] = value
		}
		fmt.Fprintln(i.Writer, formatValues(values))
		return nil, nil
	case *ReturnStatement:
		var value any
		if s.Value != nil {
			var err error
			value, err = i.evaluate(s.Value, env)
			if err != nil {
				return nil, err
			}
		}
		return &ReturnValue{Value: value}, nil
	case *BreakStatement:
		return BreakValue{}, nil
	case *WhenStatement:
		for _, branch := range s.Cases {
			condition, err := i.evaluate(branch.Condition, env)
			if err != nil {
				return nil, err
			}
			conditionBool, ok := condition.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "when condition must return bool"}
			}
			if conditionBool {
				return i.executeBlock(branch.Body, NewEnvironment(env))
			}
		}
		if s.Else != nil {
			return i.executeBlock(s.Else, NewEnvironment(env))
		}
	case *RepeatStatement:
		countValue, err := i.evaluate(s.Count, env)
		if err != nil {
			return nil, err
		}
		count, ok := numericInt(countValue)
		if !ok || count < 0 {
			return nil, &RuntimeError{Message: "repeat count must be a non-negative integer"}
		}
		for n := int64(0); n < count; n++ {
			result, err := i.executeBlock(s.Body, NewEnvironment(env))
			if err != nil {
				return nil, err
			}
			if _, ok := result.(BreakValue); ok {
				break
			}
			if _, ok := result.(*ReturnValue); ok {
				return result, nil
			}
		}
	case *ForStatement:
		iterable, err := i.evaluate(s.Iterable, env)
		if err != nil {
			return nil, err
		}
		items, ok := toSlice(iterable)
		if !ok {
			return nil, &RuntimeError{Message: "for expects a list"}
		}
		for _, item := range items {
			iterationEnv := NewEnvironment(env)
			iterationEnv.Define(s.Name, item)
			result, err := i.executeBlock(s.Body, iterationEnv)
			if err != nil {
				return nil, err
			}
			if _, ok := result.(BreakValue); ok {
				break
			}
			if _, ok := result.(*ReturnValue); ok {
				return result, nil
			}
		}
	case *WhileStatement:
		for {
			condition, err := i.evaluate(s.Condition, env)
			if err != nil {
				return nil, err
			}
			conditionBool, ok := condition.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "while condition must return bool"}
			}
			if !conditionBool {
				break
			}
			result, err := i.executeBlock(s.Body, NewEnvironment(env))
			if err != nil {
				return nil, err
			}
			if _, ok := result.(BreakValue); ok {
				break
			}
			if _, ok := result.(*ReturnValue); ok {
				return result, nil
			}
		}
	case *FunctionStatement:
		fn := &Function{Name: s.Name, Params: s.Params, Body: s.Body, Closure: env, Interpreter: i}
		env.Define(s.Name, fn)
	case *TryStatement:
		result, err := i.executeBlock(s.Body, NewEnvironment(env))
		if err != nil {
			catchEnv := NewEnvironment(env)
			catchEnv.Define(s.ErrorName, err.Error())
			return i.executeBlock(s.Catch, catchEnv)
		}
		return result, nil
	case *PassStatement:
		return nil, nil
	}
	return nil, nil
}

func (i *Interpreter) evaluate(expr Expr, env *Environment) (any, error) {
	switch e := expr.(type) {
	case *LiteralExpr:
		return e.Value, nil
	case *IdentifierExpr:
		value, ok := env.Get(e.Name)
		if !ok {
			return nil, &RuntimeError{Message: fmt.Sprintf("undefined variable %q", e.Name)}
		}
		return value, nil
	case *ListExpr:
		values := make([]any, len(e.Elements))
		for n, element := range e.Elements {
			value, err := i.evaluate(element, env)
			if err != nil {
				return nil, err
			}
			values[n] = value
		}
		return values, nil
	case *MapExpr:
		values := make(map[string]any, len(e.Entries))
		for _, entry := range e.Entries {
			value, err := i.evaluate(entry.Value, env)
			if err != nil {
				return nil, err
			}
			values[entry.Key] = value
		}
		return values, nil
	case *UnaryExpr:
		right, err := i.evaluate(e.Right, env)
		if err != nil {
			return nil, err
		}
		if e.Op == "not" {
			value, ok := right.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "operator not expects a bool"}
			}
			return !value, nil
		}
		if integer, ok := numericInt(right); ok {
			return -integer, nil
		}
		n, ok := numericFloat(right)
		if !ok {
			return nil, &RuntimeError{Message: "unary minus expects a number"}
		}
		return -n, nil
	case *BinaryExpr:
		left, err := i.evaluate(e.Left, env)
		if err != nil {
			return nil, err
		}
		if e.Op == "and" {
			leftBool, ok := left.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "operator and expects bool values"}
			}
			if !leftBool {
				return false, nil
			}
		} else if e.Op == "or" {
			leftBool, ok := left.(bool)
			if !ok {
				return nil, &RuntimeError{Message: "operator or expects bool values"}
			}
			if leftBool {
				return true, nil
			}
		}
		right, err := i.evaluate(e.Right, env)
		if err != nil {
			return nil, err
		}
		return evaluateBinary(e.Op, left, right)
	case *CallExpr:
		callee, err := i.evaluate(e.Callee, env)
		if err != nil {
			return nil, err
		}
		args := make([]any, len(e.Args))
		for n, arg := range e.Args {
			args[n], err = i.evaluate(arg, env)
			if err != nil {
				return nil, err
			}
		}
		fn, ok := callee.(callable)
		if !ok {
			return nil, &RuntimeError{Message: "value is not callable"}
		}
		return fn.Call(args)
	case *MemberExpr:
		object, err := i.evaluate(e.Object, env)
		if err != nil {
			return nil, err
		}
		if members, ok := object.(map[string]any); ok {
			value, found := members[e.Property]
			if found {
				return value, nil
			}
		}
		if namespace, ok := object.(*BuiltinNamespace); ok {
			value, found := namespace.Members[e.Property]
			if found {
				return value, nil
			}
		}
		return nil, &RuntimeError{Message: fmt.Sprintf("unknown property %q", e.Property)}
	case *IndexExpr:
		object, err := i.evaluate(e.Object, env)
		if err != nil {
			return nil, err
		}
		index, err := i.evaluate(e.Index, env)
		if err != nil {
			return nil, err
		}
		return indexValue(object, index)
	case *LambdaExpr:
		return &LambdaFunction{Params: e.Params, Body: e.Body, Closure: env, Interpreter: i}, nil
	case *PipelineExpr:
		source, err := i.evaluate(e.Source, env)
		if err != nil {
			return nil, err
		}
		for _, stageExpr := range e.Stages {
			var stage callable
			var extraArgs []any
			switch callStage := stageExpr.(type) {
			case *CallExpr:
				callee, err := i.evaluate(callStage.Callee, env)
				if err != nil {
					return nil, err
				}
				stageFn, ok := callee.(callable)
				if !ok {
					return nil, &RuntimeError{Message: "pipeline stage is not callable"}
				}
				stage = stageFn
				extraArgs = make([]any, len(callStage.Args))
				for n, arg := range callStage.Args {
					extraArgs[n], err = i.evaluate(arg, env)
					if err != nil {
						return nil, err
					}
				}
			default:
				value, err := i.evaluate(stageExpr, env)
				if err != nil {
					return nil, err
				}
				stageFn, ok := value.(callable)
				if !ok {
					return nil, &RuntimeError{Message: "pipeline stage is not callable"}
				}
				stage = stageFn
			}
			args := append([]any{source}, extraArgs...)
			source, err = stage.Call(args)
			if err != nil {
				return nil, err
			}
		}
		return source, nil
	}
	return nil, &RuntimeError{Message: "unknown expression"}
}

func evaluateBinary(op string, left, right any) (any, error) {
	switch op {
	case "==":
		if easeTypeName(left) != easeTypeName(right) {
			return false, nil
		}
		return reflect.DeepEqual(left, right), nil
	case "!=":
		if easeTypeName(left) != easeTypeName(right) {
			return true, nil
		}
		return !reflect.DeepEqual(left, right), nil
	case "and":
		if _, ok := left.(bool); !ok {
			return nil, &RuntimeError{Message: "operator and expects bool values"}
		}
		if _, ok := right.(bool); !ok {
			return nil, &RuntimeError{Message: "operator and expects bool values"}
		}
		return left.(bool) && right.(bool), nil
	case "or":
		if _, ok := left.(bool); !ok {
			return nil, &RuntimeError{Message: "operator or expects bool values"}
		}
		if _, ok := right.(bool); !ok {
			return nil, &RuntimeError{Message: "operator or expects bool values"}
		}
		return left.(bool) || right.(bool), nil
	case "<", "<=", ">", ">=":
		as, aString := left.(string)
		bs, bString := right.(string)
		if aString || bString {
			if !aString || !bString {
				return nil, &RuntimeError{Message: fmt.Sprintf("operator %s cannot compare text and a non-text value", op)}
			}
			switch op {
			case "<":
				return as < bs, nil
			case "<=":
				return as <= bs, nil
			case ">":
				return as > bs, nil
			case ">=":
				return as >= bs, nil
			}
		}
		a, aOK := numericFloat(left)
		b, bOK := numericFloat(right)
		if aOK && bOK {
			if easeTypeName(left) != easeTypeName(right) {
				return nil, &RuntimeError{Message: fmt.Sprintf("operator %s cannot compare int and float; use float() or int()", op)}
			}
			switch op {
			case "<":
				return a < b, nil
			case "<=":
				return a <= b, nil
			case ">":
				return a > b, nil
			case ">=":
				return a >= b, nil
			}
		}
		return nil, &RuntimeError{Message: fmt.Sprintf("operator %s cannot compare these values", op)}
	case "+":
		if ls, leftString := left.(string); leftString {
			rs, rightString := right.(string)
			if rightString {
				return ls + rs, nil
			}
			return nil, &RuntimeError{Message: "operator + cannot mix text and numbers; use str() for explicit conversion"}
		}
		if _, rightString := right.(string); rightString {
			return nil, &RuntimeError{Message: "operator + cannot mix text and numbers; use str() for explicit conversion"}
		}
		if easeTypeName(left) != easeTypeName(right) {
			return nil, &RuntimeError{Message: "operator + cannot mix int and float; use float() or int()"}
		}
		ai, aInt := numericInt(left)
		bi, bInt := numericInt(right)
		if aInt && bInt {
			return ai + bi, nil
		}
		a, aOk := numericFloat(left)
		b, bOk := numericFloat(right)
		if aOk && bOk {
			return a + b, nil
		}
	case "-", "*", "/", "%":
		if easeTypeName(left) != easeTypeName(right) {
			return nil, &RuntimeError{Message: fmt.Sprintf("operator %s cannot mix int and float; use float() or int()", op)}
		}
		a, aOk := numericFloat(left)
		b, bOk := numericFloat(right)
		if !aOk || !bOk {
			return nil, &RuntimeError{Message: fmt.Sprintf("operator %s expects numeric values", op)}
		}
		switch op {
		case "-":
			if ai, aInt := numericInt(left); aInt {
				if bi, bInt := numericInt(right); bInt {
					return ai - bi, nil
				}
			}
			return a - b, nil
		case "*":
			if ai, aInt := numericInt(left); aInt {
				if bi, bInt := numericInt(right); bInt {
					return ai * bi, nil
				}
			}
			return a * b, nil
		case "/":
			if b == 0 {
				return nil, &RuntimeError{Message: "division by zero"}
			}
			return a / b, nil
		case "%":
			if b == 0 {
				return nil, &RuntimeError{Message: "modulo by zero"}
			}
			if ai, aInt := numericInt(left); aInt {
				if bi, bInt := numericInt(right); bInt {
					return ai % bi, nil
				}
			}
			return math.Mod(a, b), nil
		}
	}
	return nil, &RuntimeError{Message: fmt.Sprintf("unsupported operator %s", op)}
}

func promoteNumber(a, b float64, op string, left, right any) (any, error) {
	ai, aInt := numericInt(left)
	bi, bInt := numericInt(right)
	if aInt && bInt {
		switch op {
		case "+":
			return ai + bi, nil
		case "-":
			return ai - bi, nil
		case "*":
			return ai * bi, nil
		}
	}
	switch op {
	case "+":
		return a + b, nil
	case "-":
		return a - b, nil
	case "*":
		return a * b, nil
	}
	return nil, &RuntimeError{Message: "unsupported numeric operation"}
}

func numericInt(value any) (int64, bool) {
	switch n := value.(type) {
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	}
	return 0, false
}

func numericFloat(value any) (float64, bool) {
	switch n := value.(type) {
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func truthy(value any) bool {
	if value == nil {
		return false
	}
	switch v := value.(type) {
	case bool:
		return v
	case int:
		return v != 0
	case int64:
		return v != 0
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) != 0
	default:
		return true
	}
}

func toSlice(value any) ([]any, bool) {
	switch values := value.(type) {
	case []any:
		return values, true
	case []string:
		result := make([]any, len(values))
		for n, v := range values {
			result[n] = v
		}
		return result, true
	case []int64:
		result := make([]any, len(values))
		for n, v := range values {
			result[n] = v
		}
		return result, true
	case string:
		runes := []rune(values)
		result := make([]any, len(runes))
		for n, r := range runes {
			result[n] = string(r)
		}
		return result, true
	}
	rv := reflect.ValueOf(value)
	if rv.IsValid() && (rv.Kind() == reflect.Array || rv.Kind() == reflect.Slice) {
		result := make([]any, rv.Len())
		for n := 0; n < rv.Len(); n++ {
			result[n] = rv.Index(n).Interface()
		}
		return result, true
	}
	return nil, false
}

func indexValue(object, index any) (any, error) {
	if text, ok := object.(string); ok {
		n, ok := numericInt(index)
		if !ok {
			return nil, &RuntimeError{Message: "text index must be an integer"}
		}
		runes := []rune(text)
		if n < 0 || n >= int64(len(runes)) {
			return nil, &RuntimeError{Message: "text index out of bounds"}
		}
		return string(runes[n]), nil
	}
	items, ok := toSlice(object)
	if ok {
		n, ok := numericInt(index)
		if !ok {
			return nil, &RuntimeError{Message: "list index must be an integer"}
		}
		if n < 0 || n >= int64(len(items)) {
			return nil, &RuntimeError{Message: "list index out of bounds"}
		}
		return items[n], nil
	}
	if mapping, ok := object.(map[string]any); ok {
		key, ok := index.(string)
		if !ok {
			return nil, &RuntimeError{Message: "object key must be text"}
		}
		value, exists := mapping[key]
		if !exists {
			return nil, &RuntimeError{Message: fmt.Sprintf("unknown key %q", key)}
		}
		return value, nil
	}
	return nil, &RuntimeError{Message: "value does not support indexing"}
}

func inferInput(text string) any {
	trimmed := strings.TrimSpace(text)
	if strings.EqualFold(trimmed, "true") {
		return true
	}
	if strings.EqualFold(trimmed, "false") {
		return false
	}
	if trimmed == "" {
		return ""
	}
	if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if strconv.FormatInt(n, 10) == trimmed {
			return n
		}
		return text
	}
	if n, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return n
	}
	return text
}

func normalizeJSON(value any) any {
	switch v := value.(type) {
	case []any:
		for n, item := range v {
			v[n] = normalizeJSON(item)
		}
		return v
	case map[string]any:
		for key, item := range v {
			v[key] = normalizeJSON(item)
		}
		return v
	case float64:
		if v == math.Trunc(v) {
			return int64(v)
		}
		return v
	default:
		return v
	}
}

func formatValues(values []any) string {
	parts := make([]string, len(values))
	for n, value := range values {
		parts[n] = formatValue(value)
	}
	return strings.Join(parts, " ")
}

func formatValue(value any) string {
	if value == nil {
		return "null"
	}
	switch v := value.(type) {
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, len(v))
		for n, item := range v {
			parts[n] = formatValue(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		data, err := json.Marshal(v)
		if err == nil {
			return string(data)
		}
	}
	rv := reflect.ValueOf(value)
	if rv.IsValid() {
		switch rv.Kind() {
		case reflect.Array, reflect.Slice:
			items, _ := toSlice(value)
			return formatValue(items)
		}
	}
	return fmt.Sprint(value)
}
