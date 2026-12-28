// Package once finds the private functions that only one place calls, so that a reader can ask of each whether it is
// worth the hop. [Changed] looks at what a change touched, and [In] at a whole package. Neither judges a function.
package once

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fwilkerson/jig/internal/order"
	"github.com/fwilkerson/jig/internal/typed"
)

// ErrNoCode says that there is no Go code to look at, apart from tests and generated files.
var ErrNoCode = errors.New("no Go code outside of tests")

// Function is a private function or method with one call outside of tests, and no other use there.
type Function struct {
	Path     string // from the working directory, with slashes
	Line     int
	Name     string // such as total, or Cart.total for a method
	CallPath string // the file of the call, as Path is written
	CallLine int
	Caller   string // the function that holds the call, or empty for a call in a variable's value
}

// List is what [Changed] and [In] found.
type List struct {
	Functions []Function // by file and line
	Unbuilt   []string   // files that go does not build here, as Path is written, whose functions are not in the list
}

// Changed lists the private functions with one caller that a change adds or touches. A function that only moved is not
// touched. revs is one of these, as git diff takes them:
//
//	main...HEAD    what HEAD changed since it left main
//	main..HEAD     what differs between main and HEAD
//	main           what differs between main and the files in the working directory, new ones too
//
// Changed reads the code from the working directory, so its Go files must be as the end of a range has them.
func Changed(revs string) (List, error) {
	base, end, isRange := strings.Cut(revs, "..")
	end, sinceFork := strings.CutPrefix(end, ".")

	base, err := commitHash(base)
	if err != nil {
		return List{}, err
	}

	if isRange {
		if end, err = commitHash(end); err != nil {
			return List{}, err
		}

		if changed, err := git("diff", "--name-only", end, "--", "*.go"); err != nil {
			return List{}, err
		} else if changed != "" {
			return List{}, fmt.Errorf("the Go files here differ from those at the end of %s. Commit your changes, or "+
				"check that end out", revs)
		}
	}

	if sinceFork {
		out, err := git("merge-base", base, end)
		if err != nil {
			return List{}, err
		}

		base = strings.TrimSpace(out)
	}

	// Without renames, git lists a moved file as one that is gone and one that is new.
	out, err := git("diff", "--name-status", "--no-renames", "--relative", "-z", base, "--", "*.go")
	if err != nil {
		return List{}, err
	}

	var paths []string

	before := map[string]bool{}

	// git diff leaves out a file that git does not know yet.
	if !isRange {
		added, err := git("ls-files", "--others", "--exclude-standard", "-z", "--", "*.go")
		if err != nil {
			return List{}, err
		}

		for path := range strings.SplitSeq(strings.TrimSuffix(added, "\x00"), "\x00") {
			if path != "" {
				out += "A\x00" + path + "\x00"
			}
		}
	}

	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for pair := range slices.Chunk(fields, 2) {
		if len(pair) < 2 { // git listed no file
			continue
		}

		status, path := pair[0], pair[1]

		// go build ./... reads no test, and nothing in a directory such as testdata.
		if isTest(path) || slices.ContainsFunc(strings.Split(path, "/"), order.Skips) {
			continue
		}

		if status != "D" {
			paths = append(paths, path)
		}

		if status != "A" {
			src, err := git("show", base+":./"+path)
			if err != nil {
				return List{}, err
			}

			// Without the old code of a file that does not parse, all of its functions count as touched.
			fset := token.NewFileSet()
			if f, err := parser.ParseFile(fset, path, src, parser.ParseComments); err == nil {
				for _, decl := range f.Decls {
					before[text(fset, decl, []byte(src))] = true
				}
			}
		}
	}

	return calledOnce(paths, before)
}

// In lists the private functions with one caller in the package in dir.
func In(dir string) (List, error) {
	return calledOnce(slices.DeleteFunc(order.Files(dir, "*.go"), isTest), nil)
}

type use struct {
	pos    token.Pos
	caller *types.Func
	isCall bool
}

// calledName returns total for total(items), cart.total(items) and total[int](items).
func calledName(call *ast.CallExpr) *ast.Ident {
	fun := ast.Unparen(call.Fun)

	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}

	switch f := fun.(type) {
	case *ast.Ident:
		return f
	case *ast.SelectorExpr:
		return f.Sel
	}

	return nil
}

// calledOnce lists the private functions with one call that the files at paths declare. It leaves out those whose
// source is in known.
func calledOnce(paths []string, known map[string]bool) (List, error) {
	root, err := os.Getwd()
	if err != nil {
		return List{}, err
	}

	sources := map[string][]byte{} // by absolute path

	var dirs []string

	for _, path := range paths {
		src, err := os.ReadFile(path)
		if err != nil {
			return List{}, err
		}

		if order.Generated(src) {
			continue
		}

		path, err = filepath.Abs(path)
		if err != nil {
			return List{}, err
		}

		sources[path] = src
		dirs = append(dirs, filepath.Dir(path))
	}

	if len(sources) == 0 {
		return List{}, ErrNoCode
	}

	slices.Sort(dirs)

	pkgs, err := typed.Load(root, slices.Compact(dirs)...)
	if err != nil {
		return List{}, err
	}

	fromRoot := func(path string) string {
		if rel, err := filepath.Rel(root, path); err == nil {
			path = rel
		}

		return filepath.ToSlash(path)
	}

	var list List

	built := map[string]bool{}

	for _, p := range pkgs {
		uses := functionUses(p)

		for _, f := range p.Files {
			built[p.Fset.PositionFor(f.Pos(), false).Filename] = true

			for _, decl := range f.Decls {
				decl, ok := decl.(*ast.FuncDecl)
				if !ok || decl.Name.IsExported() {
					continue
				}

				at := p.Fset.PositionFor(decl.Pos(), false)

				src, wanted := sources[at.Filename]
				if !wanted || known[text(p.Fset, decl, src)] {
					continue
				}

				// A function that also calls itself has two uses, and cannot be written in place.
				fn, _ := p.Info.Defs[decl.Name].(*types.Func)
				if len(uses[fn]) != 1 || !uses[fn][0].isCall {
					continue
				}

				call := uses[fn][0]
				callAt := p.Fset.PositionFor(call.pos, false)
				list.Functions = append(list.Functions, Function{
					Path: fromRoot(at.Filename), Line: at.Line, Name: name(fn),
					CallPath: fromRoot(callAt.Filename), CallLine: callAt.Line, Caller: name(call.caller),
				})
			}
		}
	}

	slices.SortFunc(list.Functions, func(a, b Function) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), a.Line-b.Line)
	})

	for path := range sources {
		if !built[path] {
			list.Unbuilt = append(list.Unbuilt, fromRoot(path))
		}
	}

	slices.Sort(list.Unbuilt)

	return list, nil
}

// commitHash returns the hash of the commit that rev names, or of HEAD if rev is empty.
func commitHash(rev string) (string, error) {
	out, err := exec.Command("git", "rev-parse", "--verify", "--quiet", "--end-of-options",
		cmp.Or(rev, "HEAD")+"^{commit}").Output()
	if err != nil {
		return "", fmt.Errorf("%q is neither a directory nor a commit of this repository", rev)
	}

	return strings.TrimSpace(string(out)), nil
}

// functionUses returns each place in the package that names a function, by that function.
func functionUses(p typed.Package) map[*types.Func][]use {
	uses := map[*types.Func][]use{}

	for _, f := range p.Files {
		for _, decl := range f.Decls {
			var caller *types.Func
			if fn, ok := decl.(*ast.FuncDecl); ok {
				caller, _ = p.Info.Defs[fn.Name].(*types.Func)
			}

			called := map[*ast.Ident]bool{}

			for n := range ast.Preorder(decl) {
				switch n := n.(type) {
				case *ast.CallExpr: // which comes before the name it calls
					called[calledName(n)] = true
				case *ast.Ident:
					if fn, ok := p.Info.Uses[n].(*types.Func); ok {
						uses[fn.Origin()] = append(uses[fn.Origin()], use{n.Pos(), caller, called[n]})
					}
				}
			}
		}
	}

	return uses
}

func git(args ...string) (string, error) {
	var stderr strings.Builder

	cmd := exec.Command("git", args...)
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", args[0], err, stderr.String())
	}

	return string(out), nil
}

func isTest(path string) bool { return strings.HasSuffix(path, "_test.go") }

// name returns Cart.total for a method of Cart or *Cart, and an empty string for no function.
func name(fn *types.Func) string {
	if fn == nil {
		return ""
	}

	if recv := fn.Signature().Recv(); recv != nil {
		t := recv.Type()
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}

		if named, ok := t.(*types.Named); ok {
			return named.Obj().Name() + "." + fn.Name()
		}
	}

	return fn.Name()
}

// text returns the source of a declaration with the comment above it.
func text(fset *token.FileSet, decl ast.Decl, src []byte) string {
	start := decl.Pos()
	if fn, ok := decl.(*ast.FuncDecl); ok && fn.Doc != nil {
		start = fn.Doc.Pos()
	}

	return string(src[fset.PositionFor(start, false).Offset:fset.PositionFor(decl.End(), false).Offset])
}
