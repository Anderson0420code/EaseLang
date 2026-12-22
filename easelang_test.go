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
