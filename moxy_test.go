package moxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pannagaperumal/moxy/types"
)

const fibonacci = `
func fib(n) {
	if n < 2 { return n }
	return fib(n - 1) + fib(n - 2)
}
fib(%d)`

const loop = `
total := 0
for i := 0; i < 100000; i = i + 1 { total = total + i }
total`

const rule = `
func discount(order) {
	if order["total"] > 1000 { return order["total"] * 0.1 }
	if order["customer"] == "gold" { return order["total"] * 0.05 }
	return 0
}
saved := 0.0
for i := 0; i < 2000; i = i + 1 {
	saved = saved + discount({"total": i, "customer": "gold"})
}
saved`

// Both engines must give the same answer. "error" means that both must fail without a panic.
var programs = []struct{ code, want string }{
	{"", "null"},
	{"1 + 2 * 3 - 4 / 2", "5"},
	{"1.5 + 2", "3.5"},
	{"-1.5", "-1.5"},
	{"2 > 1.5", "true"},
	{`"a" + "b"`, "ab"},
	{`"a" == "a"`, "true"},
	{`"a" != "a"`, "false"},
	{"(1 < 2) == true", "true"},
	{"!0", "false"},
	{"!(1 > 2)", "true"},
	{"x := 1", "null"},
	{"x := 1 x = 5", "5"},
	{"x := 1 if x > 0 { x = 5 } x", "5"},
	{"if false { 1 }", "null"},
	{"if true { }", "null"},
	{"if true { x := 1 }", "null"},
	{"x := if 1 > 2 { 10 } else { 20 } x", "20"},
	{"1 return 2 3", "2"},
	{`[1, "b", [3]][2][0]`, "3"},
	{"[1][5]", "null"},
	{`{"a": 1, 2: "b", true: 3}[2]`, "b"},
	{`{"a": 1}["z"]`, "null"},
	{"len([1, 2]) + len(\"abc\") + len({1: 2})", "6"},
	{"str(5) + str(true)", "5true"},

	{"i := 0 while i < 5 { i = i + 1 } i", "5"},
	{"i := 0 for i < 5 { i = i + 1 } i", "5"},
	{"s := 0 for i := 0; i < 5; i = i + 1 { s = s + i } s", "10"},
	{"i := 7 for i := 0; i < 5; i = i + 1 { } i", "7"},
	{"for i := 0; i < 5; i = i + 1 { } i", "error"},
	{"for i := 0; i < 5; i = i + 1 { i }", "null"},
	{"s := 0 for i := 0; i < 3; i = i + 1 { for j := 0; j < 3; j = j + 1 { s = s + i * j } } s", "9"},
	{"for i := 0; true; i = i + 1 { if i == 3 { return i } }", "3"},

	{"func add(a, b) { return a + b } add(1, 2) + add(3, 4)", "10"},
	{"func f(a) { b := a c := b + 1 return c } f(1) + f(2)", "5"},
	{"func f() { } f()", "null"},
	{"func f() { x := 1 } f()", "null"},
	{"func f(x) { if x { return 1 } } f(false)", "null"},
	{"func f() { for i := 0; true; i = i + 1 { if i == 4 { return i } } } 10 + f()", "14"},
	{fmt.Sprintf(fibonacci, 15), "610"},
	{"func f(n) { if n == 0 { return 0 } return f(n - 1) } f(5000)", "0"},
	{"func even(n) { if n == 0 { return true } return odd(n - 1) } func odd(n) { if n == 0 { return false } return even(n - 1) } even(10)", "true"},
	{"func twice(f, x) { return f(f(x)) } twice(func(x) { return x * 3 }, 2)", "18"},

	{"func mk(a) { return func(b) { return a + b } } mk(2)(3)", "5"},
	{"func mk() { n := 0 return func() { n = n + 1 return n } } a := mk() b := mk() a() a() b() a() * 10 + b()", "32"},
	{"func f() { n := 1 g := func() { return n } n = 2 return g() } f()", "2"},
	{"func f(n) { g := func() { n = n + 1 } g() g() return n } f(1)", "3"},
	{"func f() { return func() { return func() { return x } } } x := 4 f()()()", "4"},
	{"func a(x) { return func() { return func() { x = x + 1 return x } } } a(1)()()", "2"},
	{"func f() { g := func(n) { if n == 0 { return 0 } return g(n - 1) } return g(5) } f()", "0"},
	{"func f() { a := func() { return b() } b := func() { return 9 } return a() } f()", "9"},
	{"fs := 0 for i := 0; i < 3; i = i + 1 { if i == 1 { fs = func() { return i } } } fs()", "3"},
	{"func f() { fs := 0 for i := 0; i < 2; i = i + 1 { for j := 5; j < 6; j = j + 1 { if i == 0 { fs = func() { return j } } } } return fs() } f()", "6"},
	{"x := 1 func f() { x = x + 1 } f() f() x", "3"},

	{"nope", "error"},
	{"nope = 1", "error"},
	{"if false { x := 1 } x", "error"},
	{"func f() { if false { x := 1 } return x } f()", "error"},
	{"func f() { x = 1 } f()", "error"},
	{"for i := 0; i < 3; i = i + 1 { if i == 0 { t := 1 } } t", "error"},
	{"1 / 0", "error"},
	{"1 + true", "error"},
	{"-true", "error"},
	{`"a" - "b"`, "error"},
	{"1[0]", "error"},
	{"{[1]: 2}", "error"},
	{"{1: 2}[[1]]", "error"},
	{"1()", "error"},
	{"func f(a) { return a } f()", "error"},
	{"func f(a) { return a } f(1, 2)", "error"},
	{"len(1)", "error"},
	{"nope(1 + )", "error"},
	{"for i := nope; true; i = i + 1 { }", "error"},
	{"for i := 0; true; nope = 1 { }", "error"},
}

func outcome(result types.Object, err error) string {
	if err != nil {
		return "error"
	}
	return result.Inspect()
}

func TestBothEnginesAgree(t *testing.T) {
	for _, p := range programs {
		if got := outcome(New().Run(p.code)); got != p.want {
			t.Errorf("Run   %s\n got %s, want %s", p.code, got, p.want)
		}
		if got := outcome(New().RunVM(p.code)); got != p.want {
			t.Errorf("RunVM %s\n got %s, want %s", p.code, got, p.want)
		}
	}
	for _, code := range []string{fmt.Sprintf(fibonacci, 12), loop, rule} {
		tree, vm := outcome(New().Run(code)), outcome(New().RunVM(code))
		if tree != vm || tree == "error" {
			t.Errorf("benchmark program: Run %s, RunVM %s\n%s", tree, vm, code)
		}
	}
}

func printed(t *testing.T, run func() error) string {
	t.Helper()
	stdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	err = run()
	os.Stdout = stdout
	w.Close()
	if err != nil {
		t.Error(err)
	}
	out, _ := io.ReadAll(r)
	return string(out)
}

func TestExamplesPrintTheSame(t *testing.T) {
	files, _ := filepath.Glob("examples/standard_examples/*.pb")
	if len(files) == 0 {
		t.Fatal("no examples found")
	}
	for _, file := range files {
		code, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		tree := printed(t, func() error { _, err := New().Run(string(code)); return err })
		vm := printed(t, func() error { _, err := New().RunVM(string(code)); return err })
		if tree != vm || tree == "" {
			t.Errorf("%s: Run printed %q, RunVM printed %q", file, tree, vm)
		}
	}
}

func TestGoAndMoxyShareValues(t *testing.T) {
	for name, run := range map[string]func(*State, string) (types.Object, error){"Run": (*State).Run, "RunVM": (*State).RunVM} {
		t.Run(name, func(t *testing.T) {
			s := New()
			var kept []types.Object
			s.RegisterFunction("keep", func(args ...types.Object) types.Object { kept = args; return nil })
			if err := s.SetGlobal("enabled", false); err != nil {
				t.Fatal(err)
			}
			check := func(want string, got types.Object, err error) {
				t.Helper()
				if outcome(got, err) != want {
					t.Errorf("got %v %v, want %s", got, err, want)
				}
			}
			got, err := run(s, "keep(1, 2) if enabled { 1 } else { 2 }")
			check("2", got, err)
			got, err = run(s, "count := 1 func next(by) { count = count + by return count }")
			check("null", got, err)
			got, err = s.Call("next", 2)
			check("3", got, err)
			got, err = run(s, "other := 10 next(other)")
			check("13", got, err)
			got, _ = s.GetGlobal("count")
			check("13", got, nil)
			if len(kept) != 2 || kept[0].Inspect() != "1" {
				t.Errorf("a Go function could not keep its arguments: %v", kept)
			}
			if _, err := s.Call("next"); err == nil {
				t.Error("a wrong number of arguments must be an error")
			}
			if _, err := s.Call("next", struct{}{}); err == nil {
				t.Error("an unsupported argument must be an error")
			}
		})
	}
	a, b := New(), New()
	a.RegisterFunction("only_in_a", func(...types.Object) types.Object { return types.TRUE })
	if _, err := b.RunVM("only_in_a()"); err == nil {
		t.Error("a function registered in one state must not appear in another")
	}
}

func TestProgramsThatNeverEnd(t *testing.T) {
	for _, code := range []string{"for true { }", "for { }", "func f(n) { if n == 0 { return 0 } f(n - 1) return f(n - 1) } f(60)"} {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		start := time.Now()
		_, err := New().RunVMContext(ctx, code)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
			t.Errorf("%s: %v after %v", code, err, time.Since(start))
		}
	}
	if _, err := New().RunVM("func f() { return f() } f()"); err == nil {
		t.Error("endless recursion must be an error")
	}
}

func TestTooLargeIsAnError(t *testing.T) {
	var vars, constants strings.Builder
	vars.WriteString("func f() {")
	for i := range 300 {
		fmt.Fprintf(&vars, "v%c%c := 1\n", 'a'+i/26, 'a'+i%26)
	}
	vars.WriteString("}")
	for range 70000 {
		constants.WriteString("1\n")
	}
	for _, code := range []string{vars.String(), constants.String()} {
		if _, err := New().RunVM(code); err == nil {
			t.Error("a function that does not fit in the bytecode must be an error")
		}
	}
}

// Business rules that can change without building the Go program again.
func Example() {
	state := New()
	_, err := state.RunVM(`
		func shipping(order) {
			if order["total"] > 100 { return 0 }
			if order["country"] == "IN" { return 5 }
			return 20
		}`)
	if err != nil {
		panic(err)
	}
	cost, err := state.Call("shipping", map[string]any{"total": 80, "country": "IN"})
	fmt.Println(cost.Inspect(), err)
	// Output: 5 <nil>
}

func BenchmarkEngines(b *testing.B) {
	for _, p := range []struct{ name, code string }{
		{"fibonacci", fmt.Sprintf(fibonacci, 20)}, {"loop", loop}, {"rule", rule},
	} {
		for _, e := range []struct {
			name string
			run  func(*State, string) (types.Object, error)
		}{{"tree", (*State).Run}, {"vm", (*State).RunVM}} {
			b.Run(p.name+"/"+e.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, err := e.run(New(), p.code); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
