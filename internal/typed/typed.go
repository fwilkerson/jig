// Package typed loads the packages of a Go module with their types.
package typed

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Package is a package with the syntax and the types of its files, comments included. It holds no test file.
type Package struct {
	Fset  *token.FileSet
	Types *types.Package
	Info  *types.Info // with Types, Defs and Uses
	Files []*ast.File
}

// Object returns what the name e stands for, such as the function Println for fmt.Println. It returns nil if e is no
// name.
func (p Package) Object(e ast.Expr) types.Object {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return p.Info.Uses[e]
	case *ast.SelectorExpr:
		return p.Info.Uses[e.Sel]
	}

	return nil
}

// Load returns the packages that patterns name, as go list takes them, such as ./... for the whole module. root is a
// directory of the module, and the code must compile.
func Load(root string, patterns ...string) ([]Package, error) {
	// -export compiles each package, so the types of an import come from a file and not from its source.
	args := []string{"list", "-e", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles,CgoFiles,DepOnly", "--"}
	cmd := exec.Command("go", append(args, patterns...)...)
	cmd.Dir = root

	var stderr strings.Builder

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}

	var listed []listedPackage

	exports := map[string]string{}

	// go list prints one object after another, and no list.
	for dec := jsontext.NewDecoder(bytes.NewReader(out)); ; {
		var p listedPackage
		if err := json.UnmarshalDecode(dec, &p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}

		listed = append(listed, p)
		exports[p.ImportPath] = p.Export
	}

	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })

	var pkgs []Package

	for _, p := range listed {
		if p.DepOnly {
			continue
		}

		pkg, err := typeCheck(fset, imp, p)
		if err != nil {
			return nil, err
		}

		pkgs = append(pkgs, pkg)
	}

	return pkgs, nil
}

type listedPackage struct {
	ImportPath, Dir, Export string
	GoFiles, CgoFiles       []string
	DepOnly                 bool
}

func typeCheck(fset *token.FileSet, imp types.Importer, p listedPackage) (Package, error) {
	pkg := Package{Fset: fset, Info: &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{},
	}}
	for _, name := range slices.Concat(p.GoFiles, p.CgoFiles) {
		f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return pkg, err
		}

		pkg.Files = append(pkg.Files, f)
	}

	var err error

	conf := types.Config{Importer: imp, FakeImportC: true}
	pkg.Types, err = conf.Check(p.ImportPath, fset, pkg.Files, pkg.Info)

	return pkg, err
}
