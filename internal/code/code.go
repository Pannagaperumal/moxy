// Package code defines the bytecode shared by the compiler and the VM.
package code

// Opcode is one instruction. The comment shows its operands, in bytes.
type Opcode byte

const (
	Constant     Opcode = iota // 2: index in the constants
	Null                       //
	True                       //
	False                      //
	Pop                        //
	Add                        //
	Sub                        //
	Mul                        //
	Div                        //
	Equal                      //
	NotEqual                   //
	Less                       //
	Greater                    //
	Minus                      //
	Bang                       //
	Jump                       // 2: position
	JumpIfFalse                // 2: position. Pops the condition
	GetGlobal                  // 2: index
	DefineGlobal               // 2: index. Pops the value
	AssignGlobal               // 2: index. Keeps the value, fails if the variable is not set
	GetLocal                   // 1: slot
	DefineLocal                // 1: slot. Pops the value
	AssignLocal                // 1: slot. Keeps the value, fails if the variable is not set
	ClearLocal                 // 1: slot
	GetFree                    // 1: index in the closure
	AssignFree                 // 1: index in the closure. Keeps the value
	Array                      // 2: number of elements
	Hash                       // 2: number of keys and values
	Index                      //
	Call                       // 1: number of arguments
	Closure                    // 2: index of the function in the constants
	Return                     // Returns the top value
)
