package types

import "fmt"

// Capture says where a new closure finds one of its outer variables.
type Capture struct {
	FromLocal bool // a slot of the function that creates it, otherwise one of that function's own captures
	Index     int
}

// CompiledFunction is the bytecode of one function.
type CompiledFunction struct {
	Instructions  []byte
	Constants     []Object
	NumLocals     int // includes the parameters
	NumParameters int
	Captures      []Capture
}

func (cf *CompiledFunction) Type() ObjectType { return COMPILED_FUNCTION_OBJ }
func (cf *CompiledFunction) Inspect() string  { return fmt.Sprintf("CompiledFunction[%p]", cf) }

// Cell holds a variable that is shared between a function and the closures it creates.
type Cell struct{ Value Object }

func (c *Cell) Type() ObjectType { return "CELL" }
func (c *Cell) Inspect() string  { return "cell" }

// Closure is a compiled function together with the outer variables it uses.
type Closure struct {
	Fn   *CompiledFunction
	Free []*Cell
}

func (c *Closure) Type() ObjectType { return FUNCTION_OBJ }
func (c *Closure) Inspect() string  { return "compiled function" }
