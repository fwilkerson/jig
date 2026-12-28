package prose

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/fwilkerson/jig/internal/order"
)

// Internal is a comment that keeps a message out of what [Messages] returns. Write it for a message that no user sees,
// at the end of the message's line, or alone on the line above:
//
//	log.Printf("cache miss: %s", key) //jig:internal
const Internal = "//jig:internal"

// verb matches a verb of package fmt, such as %d, %-8s, %[1]q or %%.
var verb = regexp.MustCompile(`%[-+# 0]*(\[\d+\])?(\d+|\*)?(\.(\d+|\*)?)?(\[\d+\])?[a-zA-Z%]`)

// Message is a message in the code, such as "no order %d" in fmt.Errorf("no order %d", id). Where the message is
// a constant of the same package, Path and Line say where the constant is declared.
type Message struct {
	Path    string // from the root given to Messages, with slashes
	Line    int
	Text    string // "hello, %v!" for "hello, " + name + "!"
	Format  bool   // true if Text is a format, where %d stands for any text
	Capture string // the path of a capture that shows the message, as Path is written, or empty if none does
}

// capturedState is what one call of package capture saved, on one line.
type capturedState struct{ path, text string }

type function struct {
	key    string
	params *types.Tuple
	body   *ast.BlockStmt
}

type listedPackage struct {
	ImportPath, Dir, Export string
	GoFiles, CgoFiles       []string
	DepOnly                 bool
}

type paramKey struct {
	function string
	index    int
}

type shownExpr struct {
	expr     ast.Expr
	isFormat bool
}

// shownVars holds the parameters and fields whose text ends up on the user's screen, such as msg here:
//
//	func warn(msg string) { fmt.Println("warning: " + msg) }
type shownVars struct {
	params map[paramKey]bool // true for a format, such as the one of fmt.Errorf
	fields map[string]bool
}

type typedPackage struct {
	fset  *token.FileSet
	types *types.Package
	info  *types.Info
	files []*ast.File
}

func (m Message) hasLetter() bool {
	return strings.ContainsFunc(strings.Join(m.parts(), ""), unicode.IsLetter)
}

func (m Message) heldBy(state string) bool {
	for _, part := range m.parts() {
		_, rest, found := strings.Cut(state, part)
		if !found {
			return false
		}

		state = rest
	}

	return true
}

// parts returns "no order", "in" and "" for the format "no order %d in %s".
func (m Message) parts() []string {
	parts := []string{m.Text}
	if m.Format {
		const cut = "\x00"

		text := verb.ReplaceAllStringFunc(m.Text, func(v string) string {
			if v == "%%" {
				return "%"
			}

			return cut
		})

		parts = strings.Split(text, cut)
	}

	for i, part := range parts {
		parts[i] = singleSpaced(part)
	}

	return parts
}

func (p typedPackage) constantText(e ast.Expr) (string, bool) {
	value := p.info.Types[e].Value
	if value == nil || value.Kind() != constant.String {
		return "", false
	}

	return constant.StringVal(value), true
}

func (p typedPackage) functions() []function {
	var found []function

	for _, f := range p.files {
		for n := range ast.Preorder(f) {
			if decl, ok := n.(*ast.FuncDecl); ok && decl.Body != nil {
				fn := p.info.Defs[decl.Name].(*types.Func)
				found = append(found, function{p.key(fn), fn.Signature().Params(), decl.Body})
			}

			// No call can reach a func that is assigned to _.
			if name, lit := namedFuncLit(n); lit != nil && name.Name != "_" {
				obj := cmp.Or(p.info.Defs[name], p.info.Uses[name])
				params := p.info.Types[lit].Type.(*types.Signature).Params()
				found = append(found, function{p.key(obj), params, lit.Body})
			}
		}
	}

	return found
}

// key returns a string because go/types has two objects for an imported function. One is in the package that declares
// the function, and one in the package that imports it.
func (p typedPackage) key(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok {
		return fn.Origin().FullName()
	}

	return "var " + p.fset.PositionFor(obj.Pos(), false).String()
}

func (p typedPackage) message(e shownExpr) (token.Pos, Message) {
	if text, ok := p.constantText(e.expr); ok {
		pos := e.expr.Pos()
		if c, ok := p.object(e.expr).(*types.Const); ok && c.Pkg() == p.types {
			pos = c.Pos()
		}

		return pos, Message{Text: text, Format: e.isFormat}
	}

	var (
		pos    token.Pos
		format strings.Builder
	)

	for _, operand := range operands(e.expr) {
		text, ok := p.constantText(operand)
		if !ok {
			format.WriteString("%v")
			continue
		}

		pos = cmp.Or(pos, operand.Pos())

		if !e.isFormat {
			text = strings.ReplaceAll(text, "%", "%%")
		}

		format.WriteString(text)
	}

	return pos, Message{Text: format.String(), Format: true}
}

func (p typedPackage) messages(shown shownVars) []Message {
	var msgs []Message

	indexes := map[token.Pos]int{}

	for _, f := range p.files {
		src, _ := os.ReadFile(p.fset.File(f.Pos()).Name())
		if order.Generated(src) {
			continue
		}

		internal := internalLines(string(src))

		for _, e := range p.shownExprs(f, shown) {
			pos, msg := p.message(e)

			at := p.fset.PositionFor(pos, false)
			if internal[at.Line] || !msg.hasLetter() {
				continue
			}

			// Two calls may show the same constant.
			if i, ok := indexes[pos]; ok {
				msgs[i].Format = msgs[i].Format || msg.Format
				continue
			}

			msg.Path, msg.Line = at.Filename, at.Line
			indexes[pos] = len(msgs)
			msgs = append(msgs, msg)
		}
	}

	return msgs
}

func (p typedPackage) object(e ast.Expr) types.Object {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return p.info.Uses[e]
	case *ast.SelectorExpr:
		return p.info.Uses[e.Sel]
	}

	return nil
}

func (p typedPackage) shownArgs(call *ast.CallExpr, shown shownVars) []shownExpr {
	obj := p.object(call.Fun)
	if obj == nil {
		return nil
	}

	var args []shownExpr

	if b, ok := obj.(*types.Builtin); ok && slices.Contains([]string{"panic", "print", "println"}, b.Name()) {
		for _, arg := range call.Args {
			args = append(args, shownExpr{expr: arg})
		}

		return args
	}

	sig, ok := obj.Type().Underlying().(*types.Signature)
	if !ok || sig.Params().Len() == 0 {
		return nil
	}

	for i, arg := range call.Args {
		// Each argument of a variadic parameter belongs to the last parameter.
		index := min(i, sig.Params().Len()-1)
		param := sig.Params().At(index)

		isFormat, passedOn := shown.params[paramKey{p.key(obj), index}]
		if passedOn || showsText(obj, param) {
			args = append(args, shownExpr{arg, isFormat || param.Name() == "format"})
		}
	}

	return args
}

func (p typedPackage) shownExprs(root ast.Node, shown shownVars) []shownExpr {
	var exprs []shownExpr

	addIfShown := func(field types.Object, value ast.Expr) {
		if shown.fields[fieldKey(field)] {
			exprs = append(exprs, shownExpr{expr: value})
		}
	}

	for n := range ast.Preorder(root) {
		switch n := n.(type) {
		case *ast.CallExpr:
			exprs = append(exprs, p.shownArgs(n, shown)...)
		case *ast.CompositeLit:
			st, _ := p.info.Types[n].Type.Underlying().(*types.Struct)
			for i, elt := range n.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					name, _ := kv.Key.(*ast.Ident)
					addIfShown(p.info.Uses[name], kv.Value)
				} else if st != nil {
					addIfShown(st.Field(i), elt)
				}
			}
		case *ast.AssignStmt:
			if len(n.Lhs) == len(n.Rhs) {
				for i, target := range n.Lhs {
					addIfShown(p.object(target), n.Rhs[i])
				}
			}
		}
	}

	return exprs
}

// Messages returns each message in the code of a module by file and line, with a capture that shows it. root is the
// module's directory, and its code must compile. The doc of the command jig says what counts as a message.
//
// The string may pass through functions and fields of the module first. So "no order %d" is a message here:
//
//	func fail(format string, args ...any) error { return fmt.Errorf("shop: "+format, args...) }
//
//	return fail("no order %d", id)
//
// A capture shows a message if one of its states has the message's text, with anything in place of a verb such as %d.
// Line breaks and other white space may differ.
//
// Messages reads no test file. It also leaves out the messages in generated files, and those marked with [Internal].
func Messages(root string) ([]Message, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	pkgs, err := loadModule(root)
	if err != nil {
		return nil, err
	}

	states, err := capturedStates(root)
	if err != nil {
		return nil, err
	}

	fromRoot := func(path string) string {
		if rel, err := filepath.Rel(root, path); err == nil {
			path = rel
		}

		return filepath.ToSlash(path)
	}

	shown := findShownVars(pkgs)

	var all []Message

	for _, p := range pkgs {
		for _, msg := range p.messages(shown) {
			msg.Path = fromRoot(msg.Path)
			for _, s := range states {
				if msg.heldBy(s.text) {
					msg.Capture = fromRoot(s.path)

					break
				}
			}

			all = append(all, msg)
		}
	}

	slices.SortFunc(all, func(a, b Message) int { return cmp.Or(strings.Compare(a.Path, b.Path), a.Line-b.Line) })

	return all, nil
}

func capturedStates(root string) ([]capturedState, error) {
	captures, err := Captures(root)
	if err != nil {
		return nil, err
	}

	var states []capturedState

	for _, path := range captures {
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}

		// What comes before the first state is the header that Capture writes, and not the program's text.
		for _, state := range stateLine.Split(string(src), -1)[1:] {
			states = append(states, capturedState{path, singleSpaced(state)})
		}
	}

	return states, nil
}

// fieldKey returns "example.com/shop.Order.Note" for the field Note of the type Order.
func fieldKey(obj types.Object) string {
	field, ok := obj.(*types.Var)
	if !ok || !field.IsField() {
		return ""
	}

	scope := field.Pkg().Scope()
	for _, name := range scope.Names() {
		if t, ok := scope.Lookup(name).(*types.TypeName); ok && hasField(t, field.Origin()) {
			return field.Pkg().Path() + "." + name + "." + field.Name()
		}
	}

	// The struct type has no name, or a function declares it.
	return field.Pkg().Path() + "." + field.Name()
}

func findShownVars(pkgs []typedPackage) shownVars {
	shown := shownVars{params: map[paramKey]bool{}, fields: map[string]bool{}}

	show := func(fn function, obj types.Object, isFormat bool) (added bool) {
		if key := fieldKey(obj); key != "" && !shown.fields[key] {
			shown.fields[key], added = true, true
		}

		for i := range fn.params.Len() {
			key := paramKey{fn.key, i}
			if wasFormat, known := shown.params[key]; fn.params.At(i) == obj && (!known || isFormat && !wasFormat) {
				shown.params[key], added = isFormat, true
			}
		}

		return added
	}

	// Once fail is known to show its parameter, a function that passes its own parameter to fail shows it too.
	// So look again until a round finds nothing new.
	for added := true; added; {
		added = false

		for _, p := range pkgs {
			for _, fn := range p.functions() {
				for _, e := range p.shownExprs(fn.body, shown) {
					for _, operand := range operands(e.expr) {
						added = show(fn, p.object(operand), e.isFormat) || added
					}
				}
			}
		}
	}

	return shown
}

func hasField(t *types.TypeName, field *types.Var) bool {
	st, ok := t.Type().Underlying().(*types.Struct)
	return ok && slices.Contains(slices.Collect(st.Fields()), field)
}

func internalLines(src string) map[int]bool {
	lines := map[int]bool{}

	for i, line := range strings.Split(src, "\n") {
		number := i + 1

		code, found := strings.CutSuffix(strings.TrimSpace(line), Internal)
		switch {
		case found && code == "":
			lines[number+1] = true
		case found:
			lines[number] = true
		}
	}

	return lines
}

func loadModule(root string) ([]typedPackage, error) {
	// -export compiles each package, so the types of an import come from a file and not from its source.
	cmd := exec.Command("go", "list", "-e", "-export", "-deps",
		"-json=ImportPath,Dir,Export,GoFiles,CgoFiles,DepOnly", "./...")
	cmd.Dir = root

	var stderr strings.Builder

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}

	var listed []listedPackage

	exports := map[string]string{}

	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		var p listedPackage
		if err := dec.Decode(&p); err != nil {
			return nil, err
		}

		listed = append(listed, p)
		exports[p.ImportPath] = p.Export
	}

	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })

	var pkgs []typedPackage

	for _, p := range listed {
		if p.DepOnly {
			continue
		}

		typed, err := typeCheck(fset, imp, p)
		if err != nil {
			return nil, err
		}

		pkgs = append(pkgs, typed)
	}

	return pkgs, nil
}

func namedFuncLit(n ast.Node) (*ast.Ident, *ast.FuncLit) {
	var target, value ast.Expr

	switch n := n.(type) {
	case *ast.AssignStmt:
		if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
			target, value = n.Lhs[0], n.Rhs[0]
		}
	case *ast.ValueSpec:
		if len(n.Names) == 1 && len(n.Values) == 1 {
			target, value = n.Names[0], n.Values[0]
		}
	}

	name, isName := target.(*ast.Ident)

	lit, isFunc := value.(*ast.FuncLit)
	if !isName || !isFunc {
		return nil, nil
	}

	return name, lit
}

// operands returns a, b and c for a + b + c.
func operands(e ast.Expr) []ast.Expr {
	if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && b.Op == token.ADD {
		return append(operands(b.X), operands(b.Y)...)
	}

	return []ast.Expr{e}
}

func showsText(fn types.Object, param *types.Var) bool {
	// The method Error of the type error has no package.
	if _, ok := fn.(*types.Func); !ok || fn.Pkg() == nil {
		return false
	}

	name := fn.Name()
	switch fn.Pkg().Path() {
	case "fmt":
		return regexp.MustCompile(`^[FS]?[Pp]rint|^Errorf$`).MatchString(name)
	case "errors":
		return name == "New"
	case "log":
		return regexp.MustCompile(`^(Print|Fatal|Panic)|^SetPrefix$`).MatchString(name)
	case "testing":
		return regexp.MustCompile(`^(Error|Fatal|Skip|Log)f?$`).MatchString(name)
	case "net/http":
		return name == "Error" && param.Name() == "error"
	case "flag":
		return param.Name() == "usage"
	case "maragu.dev/gomponents":
		return name == "Text" || name == "Textf"
	}

	return false
}

// singleSpaced lets a message match a capture in which the program wrapped the message over two lines.
func singleSpaced(s string) string { return strings.Join(strings.Fields(s), " ") }

func typeCheck(fset *token.FileSet, imp types.Importer, p listedPackage) (typedPackage, error) {
	typed := typedPackage{fset: fset, info: &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{},
	}}
	for _, name := range slices.Concat(p.GoFiles, p.CgoFiles) {
		f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.ParseComments)
		if err != nil {
			return typed, err
		}

		typed.files = append(typed.files, f)
	}

	var err error

	conf := types.Config{Importer: imp, FakeImportC: true}
	typed.types, err = conf.Check(p.ImportPath, fset, typed.files, typed.info)

	return typed, err
}
