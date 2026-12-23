// Package compiler turns a syntax tree into bytecode for the VM.
package compiler

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/pannagaperumal/moxy/ast"
	"github.com/pannagaperumal/moxy/internal/code"
	"github.com/pannagaperumal/moxy/types"
)

var errTooLarge = errors.New("function is too large: too many variables, arguments, constants or instructions")

// compiler builds one function.
type compiler struct {
	fn      types.CompiledFunction
	symbols *symbols
	err     error
}

// Compile returns the program as a function without parameters. globals maps the name of each
// global variable to its index. Pass the same map again to share globals between programs.
func Compile(program *ast.Program, globals map[string]int) (*types.CompiledFunction, error) {
	c := &compiler{symbols: &symbols{globals: globals, fn: &function{}}}
	return c.finish(program.Statements)
}

func (c *compiler) finish(body []ast.Statement) (*types.CompiledFunction, error) {
	c.block(body, true)
	c.emit(code.Return)
	c.fn.NumLocals = c.symbols.fn.numLocals
	c.fn.Captures = c.symbols.fn.captures
	return &c.fn, c.err
}

func (c *compiler) fail(err error) {
	if c.err == nil {
		c.err = err
	}
}

func (c *compiler) emit(op code.Opcode) { c.fn.Instructions = append(c.fn.Instructions, byte(op)) }

func (c *compiler) emit1(op code.Opcode, operand int) {
	if operand > math.MaxUint8 {
		c.fail(errTooLarge)
	}
	c.fn.Instructions = append(c.fn.Instructions, byte(op), byte(operand))
}

// emit2 returns the position of the operand, so that a jump can be completed later.
func (c *compiler) emit2(op code.Opcode, operand int) int {
	if operand > math.MaxUint16 {
		c.fail(errTooLarge)
	}
	c.emit(op)
	c.fn.Instructions = binary.BigEndian.AppendUint16(c.fn.Instructions, uint16(operand))
	return len(c.fn.Instructions) - 2
}

// jumpHere completes an earlier jump, so that it continues at the next instruction.
func (c *compiler) jumpHere(operand int) {
	if len(c.fn.Instructions) > math.MaxUint16 {
		c.fail(errTooLarge)
	}
	binary.BigEndian.PutUint16(c.fn.Instructions[operand:], uint16(len(c.fn.Instructions)))
}

func (c *compiler) constant(op code.Opcode, value types.Object) {
	c.fn.Constants = append(c.fn.Constants, value)
	c.emit2(op, len(c.fn.Constants)-1)
}

// block compiles statements. With value set, it leaves the value of the last one on the stack.
func (c *compiler) block(statements []ast.Statement, value bool) {
	for i, s := range statements {
		c.statement(s, value && i == len(statements)-1)
	}
	if value && len(statements) == 0 {
		c.emit(code.Null)
	}
}

func (c *compiler) statement(node ast.Statement, value bool) {
	switch node := node.(type) {
	case *ast.ExpressionStatement:
		switch e := node.Expression.(type) {
		case *ast.IfExpression:
			c.ifElse(e, value)
			return
		case *ast.WhileExpression:
			c.loop(e.Condition, e.Body, nil)
		default:
			c.expression(e)
			if !value {
				c.emit(code.Pop)
			}
			return
		}
	case *ast.VarStatement:
		c.expression(node.Value)
		if sym := c.symbols.define(node.Name.Value); sym.scope == global {
			c.emit2(code.DefineGlobal, sym.index)
		} else {
			c.emit1(code.DefineLocal, sym.index)
		}
	case *ast.ReturnStatement:
		c.expression(node.ReturnValue)
		c.emit(code.Return)
		return
	case *ast.ForStatement:
		if node.Init == nil {
			c.loop(node.Condition, node.Body, node.Post)
			break
		}
		// The loop has its own variables. Clear them, because an outer loop may run this again.
		outer := c.symbols
		c.symbols = &symbols{names: map[string]symbol{}, outer: outer, fn: outer.fn}
		first := outer.fn.numLocals
		c.declare([]ast.Statement{node.Init})
		c.declare(node.Body.Statements)
		for slot := first; slot < outer.fn.numLocals; slot++ {
			c.emit1(code.ClearLocal, slot)
		}
		c.statement(node.Init, false)
		c.loop(node.Condition, node.Body, node.Post)
		c.symbols = outer
	default:
		c.fail(fmt.Errorf("can't compile %T", node))
	}
	if value {
		c.emit(code.Null)
	}
}

// declare reserves the variables of a scope before its code is compiled, so that a closure
// can use a variable that is defined after it.
func (c *compiler) declare(statements []ast.Statement) {
	for _, s := range statements {
		switch s := s.(type) {
		case *ast.VarStatement:
			c.symbols.define(s.Name.Value)
		case *ast.ForStatement:
			if s.Init == nil {
				c.declare(s.Body.Statements)
			}
		case *ast.ExpressionStatement:
			switch e := s.Expression.(type) {
			case *ast.WhileExpression:
				c.declare(e.Body.Statements)
			case *ast.IfExpression:
				c.declare(e.Consequence.Statements)
				if e.Alternative != nil {
					c.declare(e.Alternative.Statements)
				}
			}
		}
	}
}

func (c *compiler) loop(condition ast.Expression, body *ast.BlockStatement, post ast.Statement) {
	start := len(c.fn.Instructions)
	end := -1
	if condition != nil {
		c.expression(condition)
		end = c.emit2(code.JumpIfFalse, 0)
	}
	c.block(body.Statements, false)
	if post != nil {
		c.statement(post, false)
	}
	c.emit2(code.Jump, start)
	if end >= 0 {
		c.jumpHere(end)
	}
}

func (c *compiler) ifElse(node *ast.IfExpression, value bool) {
	c.expression(node.Condition)
	toElse := c.emit2(code.JumpIfFalse, 0)
	c.block(node.Consequence.Statements, value)
	if node.Alternative == nil && !value {
		c.jumpHere(toElse)
		return
	}
	toEnd := c.emit2(code.Jump, 0)
	c.jumpHere(toElse)
	if node.Alternative != nil {
		c.block(node.Alternative.Statements, value)
	} else {
		c.emit(code.Null)
	}
	c.jumpHere(toEnd)
}

var infix = map[string]code.Opcode{
	"+": code.Add, "-": code.Sub, "*": code.Mul, "/": code.Div,
	"==": code.Equal, "!=": code.NotEqual, "<": code.Less, ">": code.Greater,
}

// expression leaves exactly one value on the stack.
func (c *compiler) expression(node ast.Expression) {
	switch node := node.(type) {
	case *ast.IntegerLiteral:
		c.constant(code.Constant, &types.Integer{Value: node.Value})
	case *ast.FloatLiteral:
		c.constant(code.Constant, &types.Float{Value: node.Value})
	case *ast.StringLiteral:
		c.constant(code.Constant, &types.String{Value: node.Value})
	case *ast.Boolean:
		if node.Value {
			c.emit(code.True)
		} else {
			c.emit(code.False)
		}
	case *ast.Identifier:
		switch sym := c.symbols.resolve(node.Value); sym.scope {
		case global:
			c.emit2(code.GetGlobal, sym.index)
		case local:
			c.emit1(code.GetLocal, sym.index)
		case free:
			c.emit1(code.GetFree, sym.index)
		}
	case *ast.PrefixExpression:
		c.expression(node.Right)
		if node.Operator == "-" {
			c.emit(code.Minus)
		} else {
			c.emit(code.Bang)
		}
	case *ast.InfixExpression:
		if node.Operator == "=" {
			c.assign(node)
			return
		}
		c.expression(node.Left)
		c.expression(node.Right)
		op, ok := infix[node.Operator]
		if !ok {
			c.fail(fmt.Errorf("unknown operator %s", node.Operator))
		}
		c.emit(op)
	case *ast.IfExpression:
		c.ifElse(node, true)
	case *ast.WhileExpression:
		c.loop(node.Condition, node.Body, nil)
		c.emit(code.Null)
	case *ast.ArrayLiteral:
		for _, e := range node.Elements {
			c.expression(e)
		}
		c.emit2(code.Array, len(node.Elements))
	case *ast.HashLiteral:
		for key, value := range node.Pairs {
			c.expression(key)
			c.expression(value)
		}
		c.emit2(code.Hash, 2*len(node.Pairs))
	case *ast.IndexExpression:
		c.expression(node.Left)
		c.expression(node.Index)
		c.emit(code.Index)
	case *ast.CallExpression:
		c.expression(node.Function)
		for _, a := range node.Arguments {
			c.expression(a)
		}
		c.emit1(code.Call, len(node.Arguments))
	case *ast.FunctionLiteral:
		inner := &compiler{symbols: &symbols{names: map[string]symbol{}, outer: c.symbols, fn: &function{}}}
		for _, p := range node.Parameters {
			inner.symbols.define(p.Value)
		}
		inner.declare(node.Body.Statements)
		inner.fn.NumParameters = len(node.Parameters)
		fn, err := inner.finish(node.Body.Statements)
		if err != nil {
			c.fail(err)
		}
		c.constant(code.Closure, fn)
	default:
		c.fail(fmt.Errorf("can't compile %T", node))
	}
}

func (c *compiler) assign(node *ast.InfixExpression) {
	name, ok := node.Left.(*ast.Identifier)
	if !ok {
		c.fail(errors.New("left side of assignment must be an identifier"))
		return
	}
	c.expression(node.Right)
	switch sym := c.symbols.resolve(name.Value); sym.scope {
	case global:
		c.emit2(code.AssignGlobal, sym.index)
	case local:
		c.emit1(code.AssignLocal, sym.index)
	case free:
		c.emit1(code.AssignFree, sym.index)
	}
}
