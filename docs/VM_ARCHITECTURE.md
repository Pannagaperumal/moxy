# How the Moxy VM works

## From source to result

```mermaid
flowchart LR
    A["Source code"] -->|lexer| B["Tokens"] -->|parser| C["Syntax tree"] -->|compiler| D["Bytecode"] -->|VM| E["Result"]
```

The compiler turns each function into a flat list of small instructions. The VM runs them in one loop and keeps its working values on a stack. `1 + 2 * 3` becomes:

```text
Constant 1
Constant 2
Constant 3
Mul          takes 2 and 3, leaves 6
Add          takes 1 and 6, leaves 7
```

Walking the tree instead means several Go function calls per step, and a map lookup per variable.

## Where the speed comes from

- **Variables have numbers.** The compiler replaces each name with a position, so reading a variable is an array access.
- **Calls are cheap.** A call saves three values and continues in the same loop. The tree-walking interpreter creates a map for each call.
- **Integers have a fast path.** Other types use the same code as the tree-walking interpreter, so both engines follow the same rules.

Most of the remaining time goes to creating an object for each number. Avoiding that is the next thing to try.

## Closures

A closure can use variables of the function that created it, even after that function has returned. When a closure captures a variable, the VM moves the variable into a small shared box. Both functions then see each other's changes. Variables that are never captured stay on the stack.

## Stopping a program

- `RunVMContext` checks its context every 1,024 loops and calls.
- More than 10,000 nested calls is an error, not a crash.
- Memory is not limited.

## Limits of the bytecode

A function can have up to 256 variables, 65,536 constants and 64 KB of instructions. The compiler reports an error above that.

## Difference from the tree-walking interpreter

If a function has its own variable with the same name as a global one, and reads it before setting it, `RunVM` reports an error and `Run` reads the global one.

## Benchmarks

See the [README](../README.md#speed). The benchmark programs are in [moxy_test.go](../moxy_test.go).
