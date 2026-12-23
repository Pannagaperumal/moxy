package types

import "fmt"

// Builtins are available in every program, in both engines.
var Builtins = map[string]*Builtin{
	"print": {Fn: func(args ...Object) Object {
		for _, arg := range args {
			fmt.Println(arg.Inspect())
		}
		return NULL
	}},
	"str": {Fn: func(args ...Object) Object {
		if len(args) != 1 {
			return &Error{Message: fmt.Sprintf("wrong number of arguments. got=%d, want=1", len(args))}
		}
		return &String{Value: args[0].Inspect()}
	}},
	"len": {Fn: func(args ...Object) Object {
		if len(args) != 1 {
			return &Error{Message: fmt.Sprintf("wrong number of arguments. got=%d, want=1", len(args))}
		}
		switch arg := args[0].(type) {
		case *Array:
			return &Integer{Value: int64(len(arg.Elements))}
		case *String:
			return &Integer{Value: int64(len(arg.Value))}
		case *Hash:
			return &Integer{Value: int64(len(arg.Pairs))}
		default:
			return &Error{Message: fmt.Sprintf("argument to `len` not supported, got %s", args[0].Type())}
		}
	}},
}
