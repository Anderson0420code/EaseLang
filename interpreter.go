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
		text, err := i.bufReader.ReadString('\n')
		if err != nil && len(text) == 0 {
			if err != io.EOF {
				return nil, err
			}
			return "", nil
		}
		text = strings.TrimSuffix(text, "\n")
		text = strings.TrimSuffix(text, "\r")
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
			if truthy(keep) {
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
		return time.Now().Format(time.RFC3339), nil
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
	if ok {
		members, ok = value.(map[string]any)
		if !ok {
			panic(fmt.Sprintf("built-in namespace %q conflicts with an existing value", namespace))
		}
	} else {
		members = make(map[string]any)
		i.Globals.Define(namespace, members)
	}
	members[strings.Join(parts[1:], ".")] = builtin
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
			if truthy(condition) {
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
			if !truthy(condition) {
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
			return !truthy(right), nil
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
		return reflect.DeepEqual(left, right), nil
	case "!=":
		return !reflect.DeepEqual(left, right), nil
	case "and":
		return truthy(left) && truthy(right), nil
	case "or":
		return truthy(left) || truthy(right), nil
	case "<", "<=", ">", ">=":
		a, aOk := numericFloat(left)
		b, bOk := numericFloat(right)
		if aOk && bOk {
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
		as, aString := left.(string)
		bs, bString := right.(string)
		if aString && bString {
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
		a, aOk := numericFloat(left)
		b, bOk := numericFloat(right)
		if aOk && bOk {
			return promoteNumber(a, b, "+", left, right)
		}
	case "-", "*", "/", "%":
		a, aOk := numericFloat(left)
		b, bOk := numericFloat(right)
		if !aOk || !bOk {
			return nil, &RuntimeError{Message: fmt.Sprintf("operator %s expects numeric values", op)}
		}
		switch op {
		case "-":
			return promoteNumber(a, b, "-", left, right)
		case "*":
			return promoteNumber(a, b, "*", left, right)
		case "/":
			if b == 0 {
				return nil, &RuntimeError{Message: "division by zero"}
			}
			return a / b, nil
		case "%":
			if b == 0 {
				return nil, &RuntimeError{Message: "modulo by zero"}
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
	case float64:
		if n == math.Trunc(n) {
			return int64(n), true
		}
	case float32:
		f := float64(n)
		if f == math.Trunc(f) {
			return int64(f), true
		}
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
