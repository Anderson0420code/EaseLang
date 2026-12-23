# EaseLang
Yo IDK but I dreamed about this so I m building.

## EASE v0.1 implementation

EASE is implemented as a portable Go AST interpreter. The CLI currently runs
`.eas` source files directly without requiring a virtual environment.

```bash
make build
./bin/E.run examples/hello.eas
```

On a Unix-like system, the executable can also be installed as `E.run` in a
directory on `PATH`.

### Example

```python
#eas
name = ask "What is your name?"
output("Hello, " + name)

for i in range(3)
    output(i)

numbers = [5, 12, 18, 3, 25]
result = numbers | filter((x) => x > 10) | map((x) => x * 2)
output(result)
```

## EASE syntax reference

EASE values are dynamically declared and strongly checked at runtime. There
are no variable type declarations; values retain their types, and incompatible
operations fail with a runtime error instead of being silently coerced.

| Construct | Syntax |
|---|---|
| File mode / comment | `#eas` / `# comment` |
| Assignment | `name = expression` |
| Input / output | `name = ask "Prompt"` / `output(value, ...)` |
| Conditional | `when condition`, `otherwise when condition`, `otherwise` |
| Counted loop | `repeat count times` |
| Collection loop | `for item in collection` |
| Conditional loop | `while condition` |
| Function | `fn name(param1, param2)` |
| Return / loop exit | `return expression` / `break` |
| No-op | `pass` |
| Error handling | `try` ... `catch errorName` |
| Lambda | `(item) => expression` |
| Pipeline | `items \| filter(predicate) \| map(transform)` (single line) |
| List / map | `[1, 2]` / `{"name": "Ada", age: 37}` |
| Index / property | `items[0]` / `person["name"]` / `person.name` |
| Operators | `+ - * / %`, `== != < <= > >=`, `and or not` |

Blocks are indentation-based. Tabs and spaces cannot be mixed in indentation.
Branches, loops, functions, and `try`/`catch` bodies have local scopes;
assignments update an existing outer variable when one is in scope. `for`
loop variables are local to each iteration. A comment-only indented block is
empty; use `pass` when an explicit no-op is preferred.

### Runtime type rules

The runtime types are `int`, `float`, `text`, `bool`, `list`, `map`, and
`null`. `int` and `float` are distinct: arithmetic and ordered comparisons
require compatible operand types. Text concatenation uses `+` only for two
text values. Conditions, `and`, `or`, and `not` require `bool`. Equality
between different types is false (and inequality is true). Use `int(value)`,
`float(value)`, or `str(value)` for explicit conversion. `ask` infers `true`,
`false`, ordinary integers, and floating-point values; leading-zero integer
input such as `007` remains text.

## Built-in function reference

| Category | Function | Behavior |
|---|---|---|
| Console | `output(value, ...)` | Print values separated by spaces and end with a newline |
| Console | `Terminal.write(value, ...)` | Write values to the active terminal/cell output |
| Input | `ask(prompt?)` | Display an optional prompt and read/infer one input line |
| Typed input | `int.ask(prompt)`, `str.ask(prompt)` | Read an integer (invalid input errors) or preserve input as text |
| Conversion | `str(value)`, `int(value)`, `float(value)`, `bool(value)` | Explicitly convert; `bool` accepts only a bool |
| Introspection | `type(value)`, `len(value)` | Return runtime type name or length of text/list/map |
| Numeric | `abs(n)`, `min(values...)`, `max(values...)`, `sum(list)`, `mean(list)` | Numeric helpers; aggregates require one numeric type |
| Sequence | `range(end)` / `range(start, end[, step])` | Create an integer list; end is exclusive |
| Functional | `filter(list, predicate)`, `map(list, transform)` | Keep or transform items using one-argument lambdas |
| Text | `text.split(text, separator)` | Split text into a list |
| Text | `text.join(separator, list)` | Join list values into text |
| Text | `text.upper(text)`, `text.lower(text)`, `text.trim(text)` | Change case or trim surrounding whitespace |
| Text | `text.replace(text, old, new)` | Replace all occurrences |
| Text | `text.contains(text, part)`, `text.starts_with(text, prefix)`, `text.ends_with(text, suffix)` | Return a bool text match |
| Math | `math.round(n[, digits])`, `math.sqrt(n)`, `math.floor(n)`, `math.ceil(n)`, `math.abs(n)`, `math.pow(base, exponent)` | Numeric operations |
| List | `list.append(list, value)` | Return a new list with the value appended |
| List | `list.pop(list[, index])` | Return the removed item; defaults to the last item |
| List | `list.contains(list, value)`, `list.reverse(list)` | Test membership or return a reversed list |
| List | `list.slice(list, start[, end])` | Return a slice; end is exclusive, negative indices count from the end |
| List | `list.sort(list)` | Return a sorted list of all-int, all-float, or all-text values |
| List | `list.unique(list)` | Remove duplicates, preserving first occurrence order |
| Map | `map.keys(map)`, `map.values(map)` | Return keys (sorted) or corresponding values |
| Map | `map.has(map, key)` | Test whether a key exists |
| Map | `map.get(map, key[, default])` | Get a value or an optional default |
| Map | `map.set(map, key, value)`, `map.remove(map, key)` | Return a new map with the key set or removed |
| JSON | `json.parse(text)`, `json.stringify(value)` | Parse JSON or serialize a value |
| Random | `random.int(min, max)` | Uniform integer in the inclusive range |
| Random | `random.float()` / `random.float(max)` / `random.float(min, max)` | Random float; upper bound is exclusive |
| Random | `random.choice(list)` | Pick one item from a non-empty list |
| File | `file.read(path)`, `file.write(path, value)`, `file.append(path, value)`, `file.exists(path)` | Read, replace, append, or test a file |
| Time | `time.now()`, `time.timestamp()`, `time.sleep(seconds)` | Current RFC3339 time, Unix seconds, or sleep |

### Typed input example

Use `int.ask(prompt)` when the response must be an integer and `str.ask(prompt)`
when it must remain text. Both functions require a text prompt and read one line:

```python
#eas
age = int.ask("Age: ")
name = str.ask("Name: ")
output("Hello, " + name)
output("Next year you will be " + str(age + 1))
```

`int.ask` accepts integer input such as `007` (as the number `7`) and raises a
catchable runtime error for non-integer input. `str.ask` returns the entered
text unchanged apart from the line ending. The untyped `ask(prompt)` remains
available when automatic inference is desired.

Standard library functions are available in the Go interpreter. `#py`,
Python runtime integration, graphics, networking, and hardware APIs are not
implemented by this interpreter yet. EssayLang remains a separate concept.
