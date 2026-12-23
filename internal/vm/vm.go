// Package vm runs the bytecode made by the compiler.
package vm

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/pannagaperumal/moxy/internal/code"
	"github.com/pannagaperumal/moxy/internal/evaluator"
	"github.com/pannagaperumal/moxy/types"
)

const maxDepth = 10_000

var (
	ErrStackOverflow = errors.New("stack overflow: too many nested calls")
	errNotSet        = errors.New("variable is used before it is set")
)

// frame is a function that waits for the one it called.
type frame struct {
	closure *types.Closure
	ip      int
	base    int // where its variables start on the stack
}

var operators = map[code.Opcode]string{
	code.Add: "+", code.Sub: "-", code.Mul: "*", code.Div: "/",
	code.Equal: "==", code.NotEqual: "!=", code.Less: "<", code.Greater: ">",
}

func boolean(b bool) types.Object {
	if b {
		return types.TRUE
	}
	return types.FALSE
}

func truthy(o types.Object) bool { return o != types.FALSE && o != types.NULL }

// integers handles the most common operations without going through the evaluator.
func integers(op code.Opcode, l, r int64) types.Object {
	switch op {
	case code.Add:
		return &types.Integer{Value: l + r}
	case code.Sub:
		return &types.Integer{Value: l - r}
	case code.Mul:
		return &types.Integer{Value: l * r}
	case code.Less:
		return boolean(l < r)
	case code.Greater:
		return boolean(l > r)
	case code.Equal:
		return boolean(l == r)
	case code.NotEqual:
		return boolean(l != r)
	}
	return nil
}

// Call runs a compiled function. It stops with ctx's error when ctx ends.
func Call(ctx context.Context, cl *types.Closure, args []types.Object, globals []types.Object) (types.Object, error) {
	if len(args) != cl.Fn.NumParameters {
		return nil, fmt.Errorf("wrong number of arguments: want=%d, got=%d", cl.Fn.NumParameters, len(args))
	}
	stack := make([]types.Object, cl.Fn.NumLocals, 256)
	copy(stack, args)
	var callers []frame
	ins, ip, base := cl.Fn.Instructions, 0, 0
	steps := 0

	byte1 := func() int { ip++; return int(ins[ip-1]) }
	byte2 := func() int { ip += 2; return int(binary.BigEndian.Uint16(ins[ip-2:])) }

	for {
		op := code.Opcode(ins[ip])
		ip++
		top := len(stack) - 1

		switch op {
		case code.Constant:
			stack = append(stack, cl.Fn.Constants[byte2()])
		case code.Null:
			stack = append(stack, types.NULL)
		case code.True:
			stack = append(stack, types.TRUE)
		case code.False:
			stack = append(stack, types.FALSE)
		case code.Pop:
			stack = stack[:top]

		case code.Add, code.Sub, code.Mul, code.Div, code.Equal, code.NotEqual, code.Less, code.Greater:
			var result types.Object
			if l, ok := stack[top-1].(*types.Integer); ok {
				if r, ok := stack[top].(*types.Integer); ok {
					result = integers(op, l.Value, r.Value)
				}
			}
			if result == nil {
				result = evaluator.Infix(operators[op], stack[top-1], stack[top])
				if err, ok := result.(*types.Error); ok {
					return nil, errors.New(err.Message)
				}
			}
			stack = stack[:top]
			stack[top-1] = result

		case code.Minus:
			result := evaluator.Prefix("-", stack[top])
			if err, ok := result.(*types.Error); ok {
				return nil, errors.New(err.Message)
			}
			stack[top] = result
		case code.Bang:
			stack[top] = boolean(!truthy(stack[top]))

		case code.Jump:
			ip = byte2()
			// Every loop passes here, so this is where a program that never ends is stopped.
			if steps++; steps&1023 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
		case code.JumpIfFalse:
			target := byte2()
			if !truthy(stack[top]) {
				ip = target
			}
			stack = stack[:top]

		case code.GetGlobal:
			index := byte2()
			if globals[index] == nil {
				return nil, &NotSetError{index}
			}
			stack = append(stack, globals[index])
		case code.DefineGlobal:
			globals[byte2()] = stack[top]
			stack = stack[:top]
		case code.AssignGlobal:
			index := byte2()
			if globals[index] == nil {
				return nil, &NotSetError{index}
			}
			globals[index] = stack[top]

		case code.GetLocal:
			value := stack[base+byte1()]
			if cell, ok := value.(*types.Cell); ok {
				value = cell.Value
			}
			if value == nil {
				return nil, errNotSet
			}
			stack = append(stack, value)
		case code.DefineLocal:
			slot := base + byte1()
			if cell, ok := stack[slot].(*types.Cell); ok {
				cell.Value = stack[top]
			} else {
				stack[slot] = stack[top]
			}
			stack = stack[:top]
		case code.AssignLocal:
			slot := base + byte1()
			if cell, ok := stack[slot].(*types.Cell); ok && cell.Value != nil {
				cell.Value = stack[top]
			} else if ok || stack[slot] == nil {
				return nil, errNotSet
			} else {
				stack[slot] = stack[top]
			}
		case code.ClearLocal:
			stack[base+byte1()] = nil

		case code.GetFree:
			value := cl.Free[byte1()].Value
			if value == nil {
				return nil, errNotSet
			}
			stack = append(stack, value)
		case code.AssignFree:
			cell := cl.Free[byte1()]
			if cell.Value == nil {
				return nil, errNotSet
			}
			cell.Value = stack[top]

		case code.Array:
			first := len(stack) - byte2()
			elements := append([]types.Object(nil), stack[first:]...)
			stack = append(stack[:first], &types.Array{Elements: elements})
		case code.Hash:
			first := len(stack) - byte2()
			pairs := make(map[types.HashKey]types.HashPair, (len(stack)-first)/2)
			for i := first; i < len(stack); i += 2 {
				key, ok := stack[i].(types.Hashable)
				if !ok {
					return nil, fmt.Errorf("unusable as hash key: %s", stack[i].Type())
				}
				pairs[key.HashKey()] = types.HashPair{Key: stack[i], Value: stack[i+1]}
			}
			stack = append(stack[:first], &types.Hash{Pairs: pairs})
		case code.Index:
			result := evaluator.Index(stack[top-1], stack[top])
			if err, ok := result.(*types.Error); ok {
				return nil, errors.New(err.Message)
			}
			stack = stack[:top]
			stack[top-1] = result

		case code.Closure:
			fn := cl.Fn.Constants[byte2()].(*types.CompiledFunction)
			closure := &types.Closure{Fn: fn, Free: make([]*types.Cell, len(fn.Captures))}
			for i, capture := range fn.Captures {
				if !capture.FromLocal {
					closure.Free[i] = cl.Free[capture.Index]
					continue
				}
				// Move the variable into a cell, so that both functions see later changes.
				cell, ok := stack[base+capture.Index].(*types.Cell)
				if !ok {
					cell = &types.Cell{Value: stack[base+capture.Index]}
					stack[base+capture.Index] = cell
				}
				closure.Free[i] = cell
			}
			stack = append(stack, closure)

		case code.Call:
			numArgs := byte1()
			first := len(stack) - numArgs
			if steps++; steps&1023 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			switch callee := stack[first-1].(type) {
			case *types.Closure:
				if numArgs != callee.Fn.NumParameters {
					return nil, fmt.Errorf("wrong number of arguments: want=%d, got=%d", callee.Fn.NumParameters, numArgs)
				}
				if len(callers) == maxDepth {
					return nil, ErrStackOverflow
				}
				callers = append(callers, frame{cl, ip, base})
				for i := numArgs; i < callee.Fn.NumLocals; i++ {
					stack = append(stack, nil)
				}
				cl, ins, ip, base = callee, callee.Fn.Instructions, 0, first
			case *types.Builtin:
				// Copied, because the Go function may keep its arguments.
				result := callee.Fn(append([]types.Object(nil), stack[first:]...)...)
				if err, ok := result.(*types.Error); ok {
					return nil, errors.New(err.Message)
				}
				if result == nil {
					result = types.NULL
				}
				stack = append(stack[:first-1], result)
			default:
				return nil, fmt.Errorf("not a function: %s", callee.Type())
			}

		case code.Return:
			result := stack[top]
			if len(callers) == 0 {
				return result, nil
			}
			stack = append(stack[:base-1], result)
			caller := callers[len(callers)-1]
			callers = callers[:len(callers)-1]
			cl, ins, ip, base = caller.closure, caller.closure.Fn.Instructions, caller.ip, caller.base

		default:
			return nil, fmt.Errorf("unknown instruction %d", op)
		}
	}
}

// NotSetError reports a global variable that has no value. The caller knows its name.
type NotSetError struct{ Index int }

func (e *NotSetError) Error() string { return "identifier not found" }
