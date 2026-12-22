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

### Implemented language features

- Dynamic values and `=` assignment
- Indentation-based blocks
- `when`, `otherwise when`, and `otherwise`
- `repeat <count> times`, `for <name> in <list>`, and `while`
- Functions with `fn`, parameters, and `return`
- Arithmetic, comparison, and `and` / `or` / `not`
- Lists, map literals, and zero-based indexing
- Lambdas: `(x) => expression`
- Same-line pipelines with `|`
- `try` / `catch`
- Scoped blocks, `pass`, and comment-only empty blocks
- `ask` input inference (leading-zero integers remain text)
- Explicit `str(...)` and `int(...)` conversions; `+` accepts either two
  numbers or two strings
- Built-ins: `output`, `range`, `filter`, `map`, `mean`, `text.split`,
  `json.parse`, `random.int`, `math.round`, `file.read`, `file.write`,
  `file.exists`, `time.now`, `time.sleep`, and `Terminal.write`

Tabs and spaces may not be mixed for indentation. `#eas` selects EASE mode;
runtime errors report their source line and column. The separate EssayLang
concept is not implemented.
