// Package repl runs Moxy from the command line.
package repl

import (
	"bufio"
	"fmt"
	"io"

	"github.com/pannagaperumal/moxy"
	"github.com/pannagaperumal/moxy/types"
)

const PROMPT = ">> "

// Start reads one line at a time and prints its value.
func Start(in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)
	state := moxy.New()
	for {
		fmt.Fprint(out, PROMPT)
		if !scanner.Scan() {
			return
		}
		result, err := state.RunVM(scanner.Text())
		if err != nil {
			fmt.Fprintln(out, err)
		} else if result != types.NULL {
			fmt.Fprintln(out, result.Inspect())
		}
	}
}
