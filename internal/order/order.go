package order

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Problem says why a file is out of order. Fixed is true if [Sort] returned the file in order.
type Problem struct {
	Line  int
	Msg   string
	Fixed bool
}

// Sort returns src with its declarations in order, and the problem it found, or nil if src was in order. It returns src
// as it is where that is so, and where it cannot fix the order. The Problem's Line counts lines in src. Sort reads no
// file at path. If path ends in _test.go, Sort puts the functions that go test runs above the others. A parse error
// names path.
func Sort(path string, src []byte) ([]byte, *Problem, error) {
	f, err := parse(path, src)
	if err != nil {
		return nil, nil, err
	}

	decls := f.declarations()
	if slices.IsSortedFunc(decls, comparePlaces) {
		return src, nil, nil
	}

	if c := f.loneComment(decls); c != nil {
		return src, &Problem{Line: f.line(c.Pos()), Msg: standsAlone}, nil
	}

	var problem *Problem

	for i, d := range decls {
		below := slices.IndexFunc(decls[:i], func(prev declaration) bool { return comparePlaces(d, prev) < 0 })
		if below >= 0 {
			msg := fmt.Sprintf(outOfOrder, displayName(d.decl), displayName(decls[below].decl))
			problem = &Problem{Line: f.line(d.decl.Pos()), Msg: msg, Fixed: true}

			break
		}
	}

	// Two declarations may share a line until gofmt parts them.
	formatted, err := format.Source(src)
	if err != nil {
		return nil, nil, err
	}

	f, err = parse(path, formatted)
	if err != nil {
		return nil, nil, err
	}

	decls = f.declarations()
	for i := 1; i < len(decls); i++ {
		decls[i].cluster = decls[i-1].cluster
		if f.line(decls[i].start)-f.line(decls[i-1].end) > 1 {
			decls[i].cluster++
		}
	}

	offset := f.fset.File(f.FileStart).Offset
	sorted := slices.Clone(formatted[:offset(decls[0].start)])
	slices.SortStableFunc(decls, comparePlaces)

	for i, d := range decls {
		if i > 0 && d.cluster != decls[i-1].cluster {
			sorted = append(sorted, '\n')
		}

		sorted = append(sorted, formatted[offset(d.start):offset(d.end)]...)
		sorted = append(sorted, '\n')
	}

	// gofmt pads "func b()    {}" to line up with a longer func next to it, and sorting can part the two.
	sorted, err = format.Source(sorted)

	return sorted, problem, err
}

const (
	outOfOrder  = "%s is out of order: it goes above %s. Run go tool jig sort to fix the order."
	standsAlone = "the file is out of order, and this comment stands alone, so jig cannot tell which declaration " +
		"it belongs to. Join the comment to a declaration or delete it, then run go tool jig sort."
)

// The parts of a type within one section, from top to bottom.
type part int

const (
	definition   part = iota // type State int
	constants                // const Open State = iota
	constructors             // func NewCart() *Cart
	typeMethods              // func (c *Cart) Add(l Line)
)

// The sections of a file, from top to bottom.
type section int

const (
	publicValues   section = iota // Variables and constants, except the constants of a type in this file.
	publicEnums                   // Each type that has constants, then those.
	publicTypes                   // Every other type.
	tests                         // In a test file: the functions that go test runs.
	publicMethods                 // Each public type's constructors, then its public methods.
	publicFuncs                   // Every other public function.
	mains                         // In a main package: init, then main.
	privateValues                 // As above.
	privateEnums                  // As above.
	privateTypes                  // As above.
	privateMethods                // Each public type's private methods, and each private type's methods.
	privateFuncs                  // Every other private function.
)

type declaration struct {
	decl       ast.Decl
	place      place
	start, end token.Pos // From the doc comment through a trailing comment, like this one.
	cluster    int       // The same number for declarations written with no blank line between them.
}

type file struct {
	*ast.File
	fset *token.FileSet
	path string
}

// Two declarations with the same place stay as they were written.
type place struct {
	section  section
	typeName string
	part     part
	name     string
}

func (f *file) blockPlace(block *ast.GenDecl, blockOf map[string]*ast.GenDecl) place {
	types, part := block, definition
	if block.Tok != token.TYPE {
		types, part = blockOf[constantType(block)], constants
	}

	// Go sets variables in the order they are written, so sorting them by name could change what the program does.
	if types == nil {
		if isPublic(block) {
			return place{section: publicValues}
		}

		return place{section: privateValues}
	}

	// A type and its constants stay together, so all are public if one is.
	public, enum := isPublic(types), false

	for _, decl := range f.Decls {
		if c, ok := decl.(*ast.GenDecl); ok && blockOf[constantType(c)] == types {
			public, enum = public || isPublic(c), true
		}
	}

	// A block such as type ( a; b ) sorts by its first name, a.
	p := place{typeName: firstName(types), part: part}

	switch {
	case public && enum:
		p.section = publicEnums
	case public:
		p.section = publicTypes
	case enum:
		p.section = privateEnums
	default:
		p.section = privateTypes
	}

	return p
}

func (f *file) declarations() []declaration {
	blockOf := f.typeBlocks()

	var decls []declaration

	for _, decl := range f.Decls {
		d := declaration{decl: decl, start: decl.Pos(), end: decl.End()}

		var doc *ast.CommentGroup

		switch decl := decl.(type) {
		case *ast.FuncDecl:
			doc, d.place = decl.Doc, f.funcPlace(decl, blockOf)
		case *ast.GenDecl:
			if decl.Tok == token.IMPORT {
				continue
			}

			doc, d.place = decl.Doc, f.blockPlace(decl, blockOf)
		}

		if doc != nil {
			d.start = doc.Pos()
		}

		for _, c := range f.Comments {
			if c.Pos() >= decl.End() && f.line(c.Pos()) == f.line(decl.End()) {
				d.end = c.End()
			}
		}

		decls = append(decls, d)
	}

	return decls
}

func (f *file) funcPlace(fn *ast.FuncDecl, blockOf map[string]*ast.GenDecl) place {
	name, receiver, result := fn.Name.Name, firstTypeName(fn.Recv), firstTypeName(fn.Type.Results)

	switch {
	case fn.Recv != nil && fn.Name.IsExported() && ast.IsExported(receiver):
		return place{publicMethods, receiver, typeMethods, name}
	case fn.Recv != nil:
		return place{privateMethods, receiver, typeMethods, name}
	case f.Name.Name == "main" && slices.Contains([]string{"init", "main"}, name):
		return place{section: mains, name: name}
	case strings.HasSuffix(f.path, "_test.go") && runsAsTest(name):
		return place{section: tests, name: name}
	case strings.HasPrefix(name, "New") && blockOf[result] != nil && ast.IsExported(result):
		return place{publicMethods, result, constructors, name}
	case fn.Name.IsExported():
		return place{section: publicFuncs, name: name}
	}

	return place{section: privateFuncs, name: name}
}

// PositionFor ignores //line directives, which would give a line that is not in the file.
func (f *file) line(p token.Pos) int { return f.fset.PositionFor(p, false).Line }

func (f *file) loneComment(decls []declaration) *ast.CommentGroup {
	for _, c := range f.Comments {
		if c.Pos() < decls[0].start {
			continue // A comment under the imports stays there.
		}

		attached := func(d declaration) bool { return d.start <= c.Pos() && c.Pos() < d.end }
		if !slices.ContainsFunc(decls, attached) {
			return c
		}
	}

	return nil
}

// typeBlocks returns the declaration of each type in the file, by the type's name. In type ( a; b ), a and b share one.
func (f *file) typeBlocks() map[string]*ast.GenDecl {
	blockOf := map[string]*ast.GenDecl{}

	for _, decl := range f.Decls {
		if block, ok := decl.(*ast.GenDecl); ok && block.Tok == token.TYPE {
			for _, spec := range block.Specs {
				blockOf[spec.(*ast.TypeSpec).Name.Name] = block
			}
		}
	}

	return blockOf
}

func comparePlaces(d, e declaration) int {
	p, q := d.place, e.place

	return cmp.Or(cmp.Compare(p.section, q.section), cmp.Compare(p.typeName, q.typeName), cmp.Compare(p.part, q.part),
		cmp.Compare(p.name, q.name))
}

// constantType returns "state" for const open state = iota, and for a block that starts so. For any other declaration,
// it returns an empty string.
func constantType(block *ast.GenDecl) string {
	if block.Tok == token.CONST && len(block.Specs) > 0 {
		if t, ok := block.Specs[0].(*ast.ValueSpec).Type.(*ast.Ident); ok {
			return t.Name
		}
	}

	return ""
}

// displayName returns what a message calls decl, such as Cart.Add. If decl has no name to go by, its keyword helps the
// developer find it, as in "func _ is out of order".
func displayName(decl ast.Decl) string {
	keyword, name := "func", ""

	switch decl := decl.(type) {
	case *ast.GenDecl:
		keyword, name = decl.Tok.String(), firstName(decl)
	case *ast.FuncDecl:
		name = decl.Name.Name
		if t := firstTypeName(decl.Recv); t != "" {
			name = t + "." + name
		}
	}

	if name == "" || name == "_" {
		return strings.TrimSpace(keyword + " " + name)
	}

	return name
}

func firstName(block *ast.GenDecl) string {
	if len(block.Specs) == 0 {
		return ""
	}

	switch spec := block.Specs[0].(type) {
	case *ast.TypeSpec:
		return spec.Name.Name
	case *ast.ValueSpec:
		return spec.Names[0].Name
	}

	return ""
}

// The receiver in "func (s *Set[T]) Add()" gives "Set". The result in "func NewReader() io.Reader" gives "".
func firstTypeName(fields *ast.FieldList) string {
	if fields.NumFields() == 0 {
		return ""
	}

	t := fields.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.Ident:
			return x.Name
		case *ast.StarExpr:
			t = x.X
		case *ast.ParenExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		default:
			return ""
		}
	}
}

// isPublic reports whether another package can use any name that block declares.
func isPublic(block *ast.GenDecl) bool {
	return slices.ContainsFunc(block.Specs, func(spec ast.Spec) bool {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			return spec.Name.IsExported()
		case *ast.ValueSpec:
			return slices.ContainsFunc(spec.Names, (*ast.Ident).IsExported)
		}

		return false
	})
}

func parse(path string, src []byte) (*file, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)

	return &file{File: f, fset: fset, path: path}, err
}

func runsAsTest(name string) bool {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			// go test runs TestAdd and Test_add, but not Testing.
			first, _ := utf8.DecodeRuneInString(rest)
			return !unicode.IsLower(first)
		}
	}

	return false
}
