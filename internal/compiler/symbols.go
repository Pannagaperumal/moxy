package compiler

import "github.com/pannagaperumal/moxy/types"

type scope int

const (
	global scope = iota
	local
	free
)

type symbol struct {
	scope scope
	index int
}

// function collects what is shared by all scopes of one function.
type function struct {
	numLocals int
	captures  []types.Capture
}

// symbols is one scope: the program, a function, or a loop with its own variables.
type symbols struct {
	names map[string]symbol
	outer *symbols
	fn    *function
	// globals is set on the outermost scope only. It outlives one compilation.
	globals map[string]int
}

func (s *symbols) define(name string) symbol {
	if s.globals != nil {
		index, ok := s.globals[name]
		if !ok {
			index = len(s.globals)
			s.globals[name] = index
		}
		return symbol{global, index}
	}
	sym, ok := s.names[name]
	if !ok {
		sym = symbol{local, s.fn.numLocals}
		s.fn.numLocals++
		s.names[name] = sym
	}
	return sym
}

// resolve finds a variable. An unknown name becomes a global that is not set yet, because
// a function may use a global that is defined after it. The VM reports it if it is never set.
func (s *symbols) resolve(name string) symbol {
	if sym, ok := s.names[name]; ok {
		return sym
	}
	if s.outer == nil {
		return s.define(name)
	}
	sym := s.outer.resolve(name)
	if sym.scope == global || s.fn == s.outer.fn {
		return sym
	}
	s.fn.captures = append(s.fn.captures, types.Capture{FromLocal: sym.scope == local, Index: sym.index})
	sym = symbol{free, len(s.fn.captures) - 1}
	s.names[name] = sym
	return sym
}
