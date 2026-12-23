// Package moxy is a small scripting language that you can embed in a Go program.
package moxy

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/pannagaperumal/moxy/ast"
	"github.com/pannagaperumal/moxy/internal/compiler"
	"github.com/pannagaperumal/moxy/internal/evaluator"
	"github.com/pannagaperumal/moxy/internal/lexer"
	"github.com/pannagaperumal/moxy/internal/parser"
	"github.com/pannagaperumal/moxy/internal/vm"
	"github.com/pannagaperumal/moxy/types"
)

// State holds the global variables and functions of one Moxy interpreter.
// Use it from one goroutine at a time.
type State struct {
	Env *types.Environment

	// The VM keeps globals in a slice. indexes has the position of each name.
	indexes map[string]int
	globals []types.Object
}

// New creates a new Moxy interpreter state with built-ins registered.
func New() *State {
	s := &State{Env: types.NewEnvironment(), indexes: map[string]int{}}
	for name, builtin := range types.Builtins {
		s.Env.Set(name, builtin)
	}
	return s
}

func parse(source string) (*ast.Program, error) {
	p := parser.New(lexer.New(source))
	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		return nil, fmt.Errorf("parser errors: %s", strings.Join(p.Errors(), "; "))
	}
	return program, nil
}

// Run executes the code by walking the syntax tree. RunVM gives the same results and is faster.
func (s *State) Run(code string) (types.Object, error) {
	program, err := parse(code)
	if err != nil {
		return nil, err
	}
	result := evaluator.Eval(program, s.Env)
	if result == nil {
		return types.NULL, nil
	}
	if e, ok := result.(*types.Error); ok {
		return nil, fmt.Errorf("runtime error: %s", e.Message)
	}
	return result, nil
}

// RunVM compiles the code to bytecode and executes it.
func (s *State) RunVM(code string) (types.Object, error) {
	return s.RunVMContext(context.Background(), code)
}

// RunVMContext is RunVM with a time limit: it stops when ctx ends. It can't stop a Go
// function while it runs, and it does not limit memory.
func (s *State) RunVMContext(ctx context.Context, code string) (types.Object, error) {
	program, err := parse(code)
	if err != nil {
		return nil, err
	}
	fn, err := compiler.Compile(program, s.indexes)
	if err != nil {
		return nil, fmt.Errorf("compiler error: %w", err)
	}
	return s.callVM(ctx, &types.Closure{Fn: fn}, nil)
}

// callVM copies the globals to the VM and back, so that both engines and Go see the same values.
func (s *State) callVM(ctx context.Context, fn *types.Closure, args []types.Object) (types.Object, error) {
	s.globals = append(s.globals, make([]types.Object, len(s.indexes)-len(s.globals))...)
	for name, i := range s.indexes {
		s.globals[i], _ = s.Env.Get(name)
	}
	result, err := vm.Call(ctx, fn, args, s.globals)
	for name, i := range s.indexes {
		if s.globals[i] != nil {
			s.Env.Set(name, s.globals[i])
		}
		if e, ok := err.(*vm.NotSetError); ok && e.Index == i {
			err = fmt.Errorf("identifier not found: %s", name)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("runtime error: %w", err)
	}
	return result, nil
}

// RunFile reads a Moxy script file and executes it with RunVM.
func (s *State) RunFile(path string) (types.Object, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return s.RunVM(string(content))
}

// SetGlobal sets a global variable in the interpreter environment.
func (s *State) SetGlobal(name string, value any) error {
	obj := convertToMoxyObject(value)
	if obj == nil {
		return fmt.Errorf("unsupported type: %T", value)
	}
	s.Env.Set(name, obj)
	return nil
}

// GetGlobal retrieves a global variable from the interpreter environment.
func (s *State) GetGlobal(name string) (types.Object, bool) {
	return s.Env.Get(name)
}

// RegisterFunction makes a Go function available to Moxy code.
func (s *State) RegisterFunction(name string, fn func(args ...types.Object) types.Object) {
	s.Env.Set(name, &types.Builtin{Fn: fn})
}

// Call calls a Moxy function defined in the state.
func (s *State) Call(funcName string, args ...any) (types.Object, error) {
	fnObj, ok := s.Env.Get(funcName)
	if !ok {
		return nil, fmt.Errorf("function %s not found", funcName)
	}

	moxyArgs := make([]types.Object, len(args))
	for i, arg := range args {
		if moxyArgs[i] = convertToMoxyObject(arg); moxyArgs[i] == nil {
			return nil, fmt.Errorf("unsupported type: %T", arg)
		}
	}

	if closure, ok := fnObj.(*types.Closure); ok {
		return s.callVM(context.Background(), closure, moxyArgs)
	}
	result := evaluator.ApplyFunction(fnObj, moxyArgs)
	if e, ok := result.(*types.Error); ok {
		return nil, fmt.Errorf("runtime error: %s", e.Message)
	}
	return result, nil
}

// convertToMoxyObject converts standard Go types to Moxy objects.
func convertToMoxyObject(val any) types.Object {
	switch v := val.(type) {
	case types.Object:
		return v
	case int:
		return &types.Integer{Value: int64(v)}
	case int64:
		return &types.Integer{Value: v}
	case float64:
		return &types.Float{Value: v}
	case string:
		return &types.String{Value: v}
	case bool:
		if v {
			return types.TRUE
		}
		return types.FALSE
	case nil:
		return types.NULL
	case map[string]any:
		pairs := make(map[types.HashKey]types.HashPair)
		for k, val := range v {
			key := &types.String{Value: k}
			pVal := convertToMoxyObject(val)
			if pVal == nil {
				return nil
			}
			pairs[key.HashKey()] = types.HashPair{Key: key, Value: pVal}
		}
		return &types.Hash{Pairs: pairs}
	case []any:
		elements := make([]types.Object, len(v))
		for i, val := range v {
			if elements[i] = convertToMoxyObject(val); elements[i] == nil {
				return nil
			}
		}
		return &types.Array{Elements: elements}
	default:
		return nil
	}
}
