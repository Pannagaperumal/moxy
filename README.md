# Moxy

**A small scripting language for Go programs, with its own bytecode compiler and virtual machine.**

[![Moxy launch video: a shipping rule changes while the Go program keeps running](docs/launch.jpg)](docs/launch.mp4)

*Click the picture to watch the video, about 30 seconds with sound.*

## About

Some rules change more often than the program around them: discounts, shipping costs, alerts, plugins. Moxy lets a Go program run such rules as scripts, without a rebuild. The syntax looks like Go, and a script can only call the Go functions you give it.

Moxy has no dependencies outside Go's standard library. The lexer, parser, compiler and virtual machine (VM) are all written by hand.

## How it works

```mermaid
flowchart LR
    S["Source code"] --> L["Lexer"] -->|tokens| P["Parser"] -->|syntax tree| C["Compiler"] -->|bytecode| V["VM"]
    P -.->|syntax tree| T["Tree-walking<br/>interpreter"]
    G["Your Go program"] <-->|"functions and values"| V
```

There are two engines. `RunVM` is the fast one. `Run` walks the syntax tree, and is simpler and slower. The tests run every program through both and require the same answer. See [how the VM works](docs/VM_ARCHITECTURE.md).

## Speed

| Program | Tree-walking | VM | VM is faster by |
|---|---|---|---|
| Recursive Fibonacci(20) | 13.2 ms | 1.8 ms | 7x |
| Loop, 100,000 additions | 30.2 ms | 9.7 ms | 3x |
| Discount rule, 2,000 orders | 4.1 ms | 1.8 ms | 2x |

Median of 6 runs in December 2026 on an Intel i7-9750H laptop. The times include parsing and compiling. Run it yourself:

```bash
go test -run '^$' -bench .
```

For comparison, Python 3.12 runs the same Fibonacci in 0.9 ms on that laptop, about twice as fast as Moxy.

## Quick start

```bash
git clone https://github.com/Pannagaperumal/moxy && cd moxy
go run ./cmd/moxy examples/standard_examples/demo.pb   # run a file
go run ./cmd/moxy                                      # type code line by line
```

## Use it in Go

```go
state := moxy.New()

_, err := state.RunVM(`
    func shipping(order) {
        if order["total"] > 100 { return 0 }
        if order["country"] == "IN" { return 5 }
        return 20
    }`)

cost, err := state.Call("shipping", map[string]any{"total": 80, "country": "IN"})   // 5
```

- `RegisterFunction` makes a Go function available to scripts.
- `SetGlobal` and `GetGlobal` share values.
- `RunVMContext` stops a script when its context ends, so an endless loop can't hang your program.

See the [plugin guide](docs/PLUGINS.md) for a larger example.

## The language

```go
func fib(n) {
    if n < 2 { return n }
    return fib(n - 1) + fib(n - 2)
}

total := 0
for i := 0; i < 10; i = i + 1 {
    total = total + fib(i)
}
print(total)

counter := func() {
    n := 0
    return func() { n = n + 1 return n }
}

user := {"name": "Maya", "scores": [7, 9]}
print(user["scores"][1])
```

- **Values:** integers, floats, strings, booleans, arrays, maps, functions and null
- **Operators:** `+ - * / == != < > !`
- **Built-in functions:** `print`, `str`, `len`

## Limits

- **It is not a full sandbox.** Scripts can only reach the functions you give them, and you can set a time limit. There is no memory limit, so don't run scripts from people you don't trust.
- `Run` has no time limit, and endless recursion in it crashes the whole program. `RunVM` returns an error instead.
- There is no `%`, `<=`, `>=`, `&&` or `||`, and arrays and maps can't be changed after they are made.
- Error messages don't include line numbers.
- Moxy is young and its API may change.

## Development

```bash
go vet ./... && go test -race ./...
```

## License

[MIT](LICENSE)
