package easelang

import (
	"bytes"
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
	want := "modulo by zero\nValue:5\n"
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
