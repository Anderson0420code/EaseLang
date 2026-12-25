package easelang

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
)

func runEase(t *testing.T, source string, input string) string {
	t.Helper()
	var output bytes.Buffer
	if err := Execute(source, strings.NewReader(input), &output); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	return output.String()
}

func TestVariablesConditionsAndLoops(t *testing.T) {
	source := `#eas
score = 85
when score >= 90
    output("Excellent")
otherwise when score >= 60
    output("Pass")
otherwise
    output("Try again")

repeat 2 times
    output("Hello")

for i in range(3)
    output(i)
`
	got := runEase(t, source, "")
	want := "Pass\nHello\nHello\n0\n1\n2\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFunctionsAndPipelines(t *testing.T) {
	source := `#eas
fn add(a, b)
    return a + b

numbers = [5, 12, 18, 3, 25]
result = numbers
    | filter((x) => x > 10)
    | map((x) => x * 2)
output(add(10, 5))
output(result)
`
	// Multi-line pipelines are not yet part of v0.1; keep the pipeline on one line.
	source = `#eas
fn add(a, b)
    return a + b

numbers = [5, 12, 18, 3, 25]
result = numbers | filter((x) => x > 10) | map((x) => x * 2)
output(add(10, 5))
output(result)
`
	got := runEase(t, source, "")
	want := "15\n[24, 36, 50]\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAskInferenceAndTryCatch(t *testing.T) {
	source := `#eas
name = ask "Name:"
output(name)
try
    result = 10 / 0
catch error
    output(error)
`
	got := runEase(t, source, "Ada\n")
	want := "Name:Ada\n"
	if !strings.HasPrefix(got, want) || !strings.Contains(got, "division by zero") {
		t.Fatalf("unexpected output %q", got)
	}
}

func TestRepeatedAskReadsEachLine(t *testing.T) {
	source := `#eas
first = ask "First:"
second = ask "Second:"
output(first)
output(second)
`
	got := runEase(t, source, "Ada\nBob\n")
	want := "First:Second:Ada\nBob\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTypedAskFunctions(t *testing.T) {
	source := `#eas
count = int.ask("Count: ")
name = str.ask("Name: ")
output(type(count), count, name)
`
	got := runEase(t, source, "007\nAda\n")
	want := "Count: Name: int 7 Ada\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestIntAskReportsInvalidInput(t *testing.T) {
	source := `#eas
try
    value = int.ask("Number: ")
catch error
    output(error)
`
	got := runEase(t, source, "not a number\n")
	if !strings.Contains(got, `int.ask could not parse "not a number" as an integer`) {
		t.Fatalf("expected typed input error, got %q", got)
	}
}

func TestAskPromptAndModuloAreExpressions(t *testing.T) {
	source := `#eas
try
    output(10 % 0)
catch error
    output(error)

value = ask "Value:" + 1
output(value)
`
	got := runEase(t, source, "4\n")
	want := "line 3, column 5: modulo by zero\nValue:5\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAssignmentsRespectBlockScopeAndLoopVariables(t *testing.T) {
	source := `#eas
count = 0
when true
    count = count + 1
    local = "inside"
repeat 2 times
    count = count + 1
for item in [1, 2]
    count = count + item
loopItem = 99
for loopItem in [1, 2]
    pass
output(count)
output(loopItem)
try
    output(item)
catch error
    output("loop variable scoped")
try
    output(local)
catch error
    output("block variable scoped")
`
	got := runEase(t, source, "")
	want := "6\n99\nloop variable scoped\nblock variable scoped\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestNamespacesMapsAndConversions(t *testing.T) {
	source := `#eas
data = {"name": "Ada", age: 37}
parsed = json.parse("{\"ok\": true}")
Terminal.write(data["name"], data.age, parsed["ok"])
output(str(1) + str(2))
output(int("007"))
`
	got := runEase(t, source, "")
	want := "Ada 37 true\n12\n7\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRandomIntHandlesFullInt64Range(t *testing.T) {
	source := `#eas
value = random.int(-9223372036854775808, 9223372036854775807)
output(value)
`
	got := runEase(t, source, "")
	value, err := strconv.ParseInt(strings.TrimSpace(got), 10, 64)
	if err != nil {
		t.Fatalf("random.int output %q is not an int64: %v", got, err)
	}
	if value < -1<<63 || value > 1<<63-1 {
		t.Fatalf("random.int output out of int64 range: %d", value)
	}
}

func TestRuntimeErrorsIncludeSourceLocation(t *testing.T) {
	source := "#eas\nwhen true\n    output(missing)\n"
	var output bytes.Buffer
	err := Execute(source, strings.NewReader(""), &output)
	if err == nil || !strings.Contains(err.Error(), "line 3, column 5: undefined variable") {
		t.Fatalf("expected source location in runtime error, got %v", err)
	}
}

func TestLexerColumnsIncludeIndentation(t *testing.T) {
	_, err := Lexer("#eas\n    @\n")
	if err == nil || !strings.Contains(err.Error(), "line 2, column 5") {
		t.Fatalf("expected indented token column, got %v", err)
	}
}

func TestForIteratesUnicodeStringsAndWhileRuns(t *testing.T) {
	source := `#eas
letters = ""
for letter in "a界c"
    letters = letters + letter
count = 0
while count < 3
    count = count + 1
output(letters, count)
`
	got := runEase(t, source, "")
	want := "a界c 3\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEmptyBlocksPassAndDuplicateParameters(t *testing.T) {
	source := `#eas
when true
    # comment-only block
fn empty()
    pass
empty()
output("ok")
`
	if got := runEase(t, source, ""); got != "ok\n" {
		t.Fatalf("got %q, want %q", got, "ok\n")
	}
	tokens, err := Lexer("#eas\nfn duplicate(a, a)\n    pass\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(tokens); err == nil || !strings.Contains(err.Error(), "duplicate parameter") {
		t.Fatalf("expected duplicate parameter error, got %v", err)
	}
}

func TestAskPreservesLeadingZeroesAndPlusRequiresConsistentTypes(t *testing.T) {
	if value := inferInput("007"); value != "007" {
		t.Fatalf("inferInput(007) = %#v, want string", value)
	}
	if _, err := evaluateBinary("+", "a", int64(1)); err == nil {
		t.Fatal("mixed text and number addition should fail")
	}
	if _, err := evaluateBinary("+", int64(1), "a"); err == nil {
		t.Fatal("mixed number and text addition should fail")
	}
}

func TestRuntimeStrongTyping(t *testing.T) {
	if _, err := evaluateBinary("+", int64(1), float64(2)); err == nil {
		t.Fatal("int and float addition should fail")
	}
	if _, err := evaluateBinary("+", "a", int64(1)); err == nil {
		t.Fatal("text and int addition should fail")
	}
	if _, err := evaluateBinary("<", int64(1), float64(2)); err == nil {
		t.Fatal("int and float comparison should fail")
	}
	if _, err := evaluateBinary("and", int64(1), true); err == nil {
		t.Fatal("and should require bool operands")
	}
	equal, err := evaluateBinary("==", int64(1), float64(1))
	if err != nil {
		t.Fatal(err)
	}
	if equal.(bool) {
		t.Fatal("int and float should not be equal under strong typing")
	}
	value, err := evaluateBinary("+", float64(1.25), float64(2.5))
	if err != nil || value.(float64) != 3.75 {
		t.Fatalf("float addition = %#v, %v", value, err)
	}
	value, err = evaluateBinary("+", int64(1), int64(2))
	if err != nil || value.(int64) != 3 {
		t.Fatalf("int addition = %#v, %v", value, err)
	}
}

func TestStrongTypingConditionsAndBuiltins(t *testing.T) {
	source := `#eas
try
    when 1
        output("bad")
catch error
    output(error)
try
    notValue = not 1
catch error
    output(error)
try
    output(bool("true"))
catch error
    output(error)
try
    output(1 + 2.5)
catch error
    output(error)
`
	got := runEase(t, source, "")
	if !strings.Contains(got, "when condition must return bool") ||
		!strings.Contains(got, "operator not expects a bool") ||
		!strings.Contains(got, "bool expects a bool value") ||
		!strings.Contains(got, "cannot mix int and float") {
		t.Fatalf("unexpected strong-typing output %q", got)
	}
}

func TestExpandedBuiltins(t *testing.T) {
	source := `#eas
output(len("界ab"))
output(type(42), type("text"), type([1, 2]), type({"a": 1}))
output(abs(-12), min([3, 1, 2]), max(4, 9, 2), sum([1, 2, 3]))
output(float("3.5"), int("42"))
output(text.upper("ease"), text.lower("EASE"), text.trim("  hi "))
output(text.replace("a-b-a", "-", "_"), text.contains("ease", "as"), text.starts_with("ease", "ea"), text.ends_with("ease", "se"))
output(text.join("-", [1, 2, 3]))
output(math.sqrt(9), math.floor(3.8), math.ceil(3.1), math.abs(-4), math.pow(2, 8))
items = list.append([1, 2], 3)
output(items, list.reverse(items), list.contains(items, 2))
mapping = {"b": 2, "a": 1}
output(map.keys(mapping), map.values(mapping), map.has(mapping, "a"), map.has(mapping, "z"))
output(json.stringify(mapping))
output(random.choice([10, 20, 30]) >= 10)
`
	got := runEase(t, source, "")
	wantLines := []string{
		"3",
		"int text list map",
		"12 1 9 6",
		"3.5 42",
		"EASE ease hi",
		"a_b_a true true true",
		"1-2-3",
		"3 3 4 4 256",
		"[1, 2, 3] [3, 2, 1] true",
		"[a, b] [1, 2] true false",
		`{"a":1,"b":2}`,
		"true",
	}
	want := strings.Join(wantLines, "\n") + "\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAdditionalListAndMapBuiltins(t *testing.T) {
	source := `#eas
items = [5, 1, 3, 1, 2]
sorted = list.sort(items)
unique = list.unique(items)
middle = list.slice(sorted, 1, 4)
appended = list.append(items, 9)
mapping = {"a": 1}
updated = map.set(mapping, "b", 2)
removed = map.remove(updated, "a")
output(sorted, unique, middle, items, appended)
output(map.get(mapping, "missing", 99), map.keys(removed), mapping["a"])
`
	got := runEase(t, source, "")
	want := "[1, 1, 2, 3, 5] [5, 1, 3, 2] [1, 2, 3] [5, 1, 3, 1, 2] [5, 1, 3, 1, 2, 9]\n99 [b] 1\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTryPreservesControlFlow(t *testing.T) {
	source := `#eas
fn stop()
    try
        return 7
    catch error
        output(error)

output(stop())
`
	got := runEase(t, source, "")
	want := "7\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLexerRejectsMixedIndentation(t *testing.T) {
	_, err := Lexer("#eas\nif x\n\t output\n")
	if err == nil {
		t.Fatal("Lexer() should reject mixed tabs and spaces")
	}
}

func TestIntegerModuloShortCircuitAndTimeNowArity(t *testing.T) {
	source := `#eas
output(type(10 % 3), (10 % 3) + 1)
output(type(5.5 % 2.0), 5.5 % 2.0)
output(false and (1 / 0 == 0), true or (1 / 0 == 0))
try
    time.now(1)
catch err
    output(err)
`
	got := runEase(t, source, "")
	want := "int 2\nfloat 1.5\nfalse true\nline 6, column 5: time.now expects no arguments\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFunctionalTextAndCollectionEnhancements(t *testing.T) {
	source := `#eas
nums = [1, 2, 3, 4]
output(nums | reduce((acc, x) => acc + x, 0))
output(reduce(nums, (acc, x) => acc * x))
output(any(nums, (x) => x > 3), all(nums, (x) => x > 0), find(nums, (x) => x > 2))
output(zip(["a", "b"], [1, 2, 3]))
output(enumerate(["x", "y"]))

output(text.format("Hi {}, {{age}}={}", "Ada", 37))
output(text.slice("a界bc", 1, -1), text.index_of("a界bc", "b"))
output(text.lines("one\r\ntwo\nthree"))

base = [10, 30]
inserted = list.insert(base, 1, 20)
removed = list.remove_at(inserted, -1)
output(inserted, removed, list.index_of(inserted, 20), list.index_of(inserted, 99))
output(list.flatten([[1, 2], 3, [4]]))

merged = map.merge({"a": 1, "b": 2}, {"b": 20, "c": 3})
output(map.entries(merged))
output(math.clamp(15, 0, 10), math.clamp(-2.5, 0.0, 1.0))
output(type(cli.args()))
`
	got := runEase(t, source, "")
	wantLines := []string{
		"10",
		"24",
		"true true 3",
		"[[a, 1], [b, 2]]",
		"[[0, x], [1, y]]",
		"Hi Ada, {age}=37",
		"界b 2",
		"[one, two, three]",
		"[10, 20, 30] [10, 20] 1 -1",
		"[1, 2, 3, 4]",
		"[[a, 1], [b, 20], [c, 3]]",
		"10 0",
		"list",
	}
	want := strings.Join(wantLines, "\n") + "\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestTypedFloatBoolAskAndFileLineHelpers(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/sample.txt"
	source := `#eas
pi = float.ask("Pi: ")
ok = bool.ask("Ok: ")
output(type(pi), pi, type(ok), ok)
file.write("` + path + `", "line1\r\nline2")
output(file.read_lines("` + path + `"))
file.delete("` + path + `")
output(file.exists("` + path + `"))
`
	got := runEase(t, source, "3.14\nyes\n")
	want := "Pi: Ok: float 3.14 bool true\n[line1, line2]\nfalse\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}


