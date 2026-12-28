package order

import (
	"cmp"
	"fmt"
	"reflect"
	"testing"
)

func TestSort(t *testing.T) {
	testSort(t, map[string]orderCase{
		"a file of each kind of declaration, with doc comments": {
			src:     shuffled,
			want:    sample,
			problem: fixed(10, "parse", "round"),
		},
		"names sort as plain strings": {
			src: `package p

func Update() {}

func URL() {}
`,
			want: `package p

func URL() {}

func Update() {}
`,
			problem: fixed(5, "URL", "Update"),
		},
		"a blank name is shown with its keyword": {
			src: `package p

func _() {}

var _ = 1
`,
			want: `package p

var _ = 1

func _() {}
`,
			problem: fixed(5, "var _", "func _"),
		},
		"init and main stand between the halves of a main package": {
			src: `package main

func a() {}

type t int

func main() {}

func init() { a() }

func A() {}

func init() {}
`,
			want: `package main

func A() {}

func init() { a() }

func init() {}

func main() {}

type t int

func a() {}
`,
			problem: fixed(5, "t", "a"),
		},
		"init is a private function of any other package": {
			src: `package p

func A() {}

func a() {}

func init() { a() }

func init() {}

func z() {}
`,
		},
	})
}

func TestSortComments(t *testing.T) {
	testSort(t, map[string]orderCase{
		"a comment under the imports stays there": {
			path: "p_test.go",
			src: `package p

import "testing"

// These tests need no network.

func help() {}

func assert() {}

func (f fake) Get() {}

func TestB(t *testing.T) {}

// want is a sum.
var want = 1

func Testing() {}

func TestA(t *testing.T) {}

type fake struct{}
`,
			want: `package p

import "testing"

// These tests need no network.

func TestA(t *testing.T) {}

func TestB(t *testing.T) {}

func Testing() {}

// want is a sum.
var want = 1

type fake struct{}

func (f fake) Get() {}

func assert() {}

func help() {}
`,
			problem: fixed(9, "assert", "help"),
		},
		"a comment that touches the first declaration moves with it": {
			src: `package p

import "io" // For b.

// b reads.
func b(io.Reader) {}

func a() {}
`,
			want: `package p

import "io" // For b.

func a() {}

// b reads.
func b(io.Reader) {}
`,
			problem: fixed(8, "a", "b"),
		},
		"a comment that stands alone stops the fix": {
			src: `package p

func b() {}

// Helpers.

func a() {}
`,
			problem: &Problem{5, standsAlone, false},
		},
		"a comment after the last declaration stops the fix": {
			src: `package p

func b() {}

func a() {}

// More to come.
`,
			problem: &Problem{7, standsAlone, false},
		},
		"a comment may stand alone in a file that is in order": {
			src: `package p

func a() {}

// Helpers.

func b() {}
`,
		},
		"a line directive moves no problem": {
			src: `package p

//line x.go:900

func b() {}

func a() {}
`,
			want: `package p

//line x.go:900

func a() {}

func b() {}
`,
			problem: fixed(7, "a", "b"),
		},
	})
}

func TestSortOfTypes(t *testing.T) {
	testSort(t, map[string]orderCase{
		"a block of types sorts by its first name, and its types' constants follow it": {
			src: `package p

type b int

type (
	a int
	c int
)

const one c = 1

const two = c(2)
`,
			want: `package p

const two = c(2)

type (
	a int
	c int
)

const one c = 1

type b int
`,
			problem: fixed(5, "a", "b"),
		},
		"a private type with a public constant is public, but its methods are not": {
			src: `package p

func (s state) String() string { return "" }

type T struct{}

type state int

const Open state = 1
`,
			want: `package p

type state int

const Open state = 1

type T struct{}

func (s state) String() string { return "" }
`,
			problem: fixed(5, "T", "state.String"),
		},
		"methods group by type, even a type of another file": {
			src: `package p

func (z Z) A() {}

func (m *M[K, V]) b() {}

func (m *M[K, V]) C() {}
`,
			want: `package p

func (m *M[K, V]) C() {}

func (z Z) A() {}

func (m *M[K, V]) b() {}
`,
			problem: fixed(7, "M.C", "Z.A"),
		},
		"a constructor returns a type of the file": {
			src: `package p

import "io"

type T[K any] struct{}

func NewT[K any]() (*T[K], error) { return nil, nil }

func (t T[K]) A() {}

func Add() {}

func NewOther() Other { return Other{} }

func NewReader() io.Reader { return nil }
`,
		},
	})
}

func TestSortSpacing(t *testing.T) {
	testSort(t, map[string]orderCase{
		"functions with no blank line between them keep none": {
			src: `package p

func b() {}
func a() {}

var _ = 1

func _() {}
`,
			want: `package p

var _ = 1

func _() {}

func a() {}
func b() {}
`,
			problem: fixed(4, "a", "b"),
		},
		"functions line up only with their new neighbors": {
			src: `package p

func long() {} // one
func b()    {} // two

func c() {}
`,
			want: `package p

func b() {} // two

func c() {}

func long() {} // one
`,
			problem: fixed(4, "b", "long"),
		},
	})
}

const sample = `package cart

import "errors"

var (
	errEmpty = errors.New("the cart is empty")
	ErrFull  = errors.New("the cart is full") // One public name makes the block public.
)

// MaxLines is public, so it goes above what is private.
const MaxLines = 50

type State int

const ( // The constants of a type stay under it, the private ones too.
	Open State = iota
	paid
)

const lost State = -1

// Cart holds lines.
type Cart struct{ lines []line }

// NewCart is a constructor.
func NewCart() *Cart { return &Cart{} }

// Add is a public method.
func (c *Cart) Add(l line) error { return ErrFull }

func (c *Cart) Total() int {
	// A comment inside a body stays there.
	return len(c.lines)
}

func (s State) String() string { return "" }

// Checkout is a public function.
func Checkout(c *Cart) error { return nil }

// NewLine returns a private type, but other packages can call it.
func NewLine() line { return line{} }

var zero = line{}

const half = 2 // It stays below zero, as it was written.

type unit int

const gram unit = 1

type line struct{ price int }

// price is a private method.
func (c *Cart) price(l line) int { return l.price } // It ignores c.

func (s State) final() bool { return s == paid }

// String is a method of a private type.
func (l line) String() string { return "" }

func (l line) double() line { return l }

func init() { _ = zero }

/*
parse is a private function.
*/
func parse(s string) (line, error) { return line{}, nil }

func round(n int) int { return n }
`

const shuffled = `package cart

import "errors"

func round(n int) int { return n }

/*
parse is a private function.
*/
func parse(s string) (line, error) { return line{}, nil }

func (l line) double() line { return l }

// Checkout is a public function.
func Checkout(c *Cart) error { return nil }

var zero = line{}

const gram unit = 1

const ( // The constants of a type stay under it, the private ones too.
	Open State = iota
	paid
)

const lost State = -1

// price is a private method.
func (c *Cart) price(l line) int { return l.price } // It ignores c.

var (
	errEmpty = errors.New("the cart is empty")
	ErrFull  = errors.New("the cart is full") // One public name makes the block public.
)

type line struct{ price int }

func (s State) final() bool { return s == paid }

func init() { _ = zero }

func (c *Cart) Total() int {
	// A comment inside a body stays there.
	return len(c.lines)
}

const half = 2 // It stays below zero, as it was written.

func (s State) String() string { return "" }

// NewLine returns a private type, but other packages can call it.
func NewLine() line { return line{} }

type State int

// Add is a public method.
func (c *Cart) Add(l line) error { return ErrFull }

// MaxLines is public, so it goes above what is private.
const MaxLines = 50

// Cart holds lines.
type Cart struct{ lines []line }

// String is a method of a private type.
func (l line) String() string { return "" }

// NewCart is a constructor.
func NewCart() *Cart { return &Cart{} }

type unit int
`

type orderCase struct {
	path    string // p.go if empty
	src     string
	want    string   // src if empty
	problem *Problem // nil if src is in order
}

func fixed(line int, name, below string) *Problem {
	return &Problem{Line: line, Msg: fmt.Sprintf(outOfOrder, name, below), Fixed: true}
}

func testSort(t *testing.T, cases map[string]orderCase) {
	for rule, tc := range cases {
		t.Run(rule, func(t *testing.T) {
			path, want := cmp.Or(tc.path, "p.go"), cmp.Or(tc.want, tc.src)

			got, problem, err := Sort(path, []byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}

			if string(got) != want {
				t.Errorf("Sort returned\n%s\nwant\n%s", got, want)
			}

			if !reflect.DeepEqual(problem, tc.problem) {
				t.Errorf("Sort found %+v; want %+v", problem, tc.problem)
			}

			again, _, err := Sort(path, got)
			if err != nil {
				t.Fatal(err)
			}

			if string(again) != string(got) {
				t.Errorf("a second Sort changed\n%s\nto\n%s", got, again)
			}
		})
	}
}
