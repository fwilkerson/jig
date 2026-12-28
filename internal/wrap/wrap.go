// Package wrap wraps long paragraphs in the comments of Go code, as rumdl does in Markdown. [Comments] says which.
package wrap

import (
	"bytes"
	"go/ast"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Comments returns src with each paragraph of a // comment wrapped where it has a line over 120 columns. It leaves out
// what it cannot wrap without a change to what the comment says:
//
//   - a comment behind code, one between /* and */, and the C code above import "C"
//   - a directive, a marker such as +optional or @Param, code, a heading, a table and a link's URL
//   - a paragraph with a word that is itself too long
//   - a paragraph right above a line that is indented by spaces, since that may continue it or be code
//
// The error is that of the parser, if src is no Go code.
func Comments(src []byte) ([]byte, error) {
	if !slices.ContainsFunc(strings.Split(string(src), "\n"), tooLong) {
		return src, nil
	}

	fset := token.NewFileSet()

	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	offset := fset.File(f.FileStart).Offset

	var result []byte

	copied := 0

	for _, group := range f.Comments {
		start, end := offset(group.Pos()), offset(group.End())
		indent := string(src[bytes.LastIndexByte(src[:start], '\n')+1 : start])

		isBlock := func(c *ast.Comment) bool { return strings.HasPrefix(c.Text, "/*") }
		if strings.TrimSpace(indent) != "" || slices.ContainsFunc(group.List, isBlock) || isCgoPreamble(f, group) {
			continue
		}

		var lines []string
		for _, c := range group.List {
			lines = append(lines, indent+c.Text)
		}

		wrapped := strings.Join(wrapLong(lines, indent), "\n")

		result = append(result, src[copied:start]...)
		result = append(result, strings.TrimPrefix(wrapped, indent)...)
		copied = end
	}

	return append(result, src[copied:]...), nil
}

// maxColumns and tab are as lll has them in jig's config of golangci-lint.
const (
	maxColumns = 120
	tab        = "    "
)

var (
	// textLine matches a line of a comment. Its groups are the indentation, the marker of a list item, and the text.
	textLine = regexp.MustCompile(`^\s*// ( *)((?:[-*+•]|\d+[.)]) +)?(\S.*)$`)
	marker   = regexp.MustCompile(`^([-*+•#]|\d+[.)])$`)

	// fixedText matches a line that is a heading, a link's URL, a marker for a tool such as +optional or @Param, a row
	// of a table, the rule below one, or a part of code that is not indented. Two spaces that do not end a sentence are
	// taken for the gap between two columns.
	fixedText = regexp.MustCompile(`^[+@]\w|^SPDX-|^#+ |^\[[^\]]+\]: |^\||\|$|^[-=+:| ]+$|[^.?!:)]  |\t|[({}\\]$|:=`)
)

// A paragraph is a run of lines in a comment that can be wrapped as one.
type paragraph struct {
	end         int    // the index of the line after it
	first, rest string // what its first line and the others start with
	text        []string
}

// wrap returns the lines of p, each with as many words as fit. It returns nil if a word does not fit.
func (p paragraph) wrap() []string {
	var words []string

	for word := range strings.SplitSeq(strings.Join(p.text, " "), " ") {
		switch {
		case word == "":
		case len(words) > 0 && marker.MatchString(word): // at the start of a line, it would begin a list or a heading
			words[len(words)-1] += " " + word
		default:
			words = append(words, word)
		}
	}

	var lines [][]string

	start := p.first

	for len(words) > 0 {
		n := 1
		for n < len(words) && !tooLong(start+strings.Join(words[:n+1], " ")) {
			n++
		}

		lines = append(lines, words[:n:n])
		words, start = words[n:], p.rest
	}

	// The last word gets company from the line above.
	if last := len(lines) - 1; last > 0 && len(lines[last]) == 1 && len(lines[last-1]) > 2 {
		above := lines[last-1]

		joined := []string{above[len(above)-1], lines[last][0]}
		if !tooLong(p.rest + strings.Join(joined, " ")) {
			lines[last-1], lines[last] = above[:len(above)-1], joined
		}
	}

	var wrapped []string

	start = p.first
	for _, line := range lines {
		wrapped = append(wrapped, start+strings.Join(line, " "))
		start = p.rest
	}

	if slices.ContainsFunc(wrapped, tooLong) {
		return nil
	}

	return wrapped
}

// docWords returns the words that go doc shows for a comment, without the markers of lists, which it can change.
func docWords(lines []string) []string {
	group := &ast.CommentGroup{}
	for _, line := range lines {
		group.List = append(group.List, &ast.Comment{Text: strings.TrimSpace(line)})
	}

	shown := (&comment.Printer{}).Text(new(comment.Parser).Parse(group.Text()))

	return slices.DeleteFunc(strings.Fields(string(shown)), marker.MatchString)
}

// isCgoPreamble reports whether group is the C code that cgo reads above import "C".
func isCgoPreamble(f *ast.File, group *ast.CommentGroup) bool {
	return slices.ContainsFunc(f.Decls, func(decl ast.Decl) bool {
		imports, ok := decl.(*ast.GenDecl)

		return ok && imports.Tok == token.IMPORT && slices.ContainsFunc(imports.Specs, func(s ast.Spec) bool {
			spec := s.(*ast.ImportSpec)
			return spec.Path.Value == `"C"` && (imports.Doc == group || spec.Doc == group)
		})
	})
}

// paragraphs finds the paragraphs in the lines of a comment. It passes over examples of code, which are indented.
func paragraphs(lines []string, indent string) []paragraph {
	var found []paragraph

	open := false // whether the next line can continue the last paragraph
	bullet := 0   // how far the marker of the current list item is indented
	hang := 0     // how far its text is indented, or 0 outside of a list
	inCode := false

	for i, line := range lines {
		m := textLine.FindStringSubmatch(line)
		if m == nil {
			open = false
			inCode = inCode || strings.HasPrefix(strings.TrimSpace(line), "//\t")

			continue
		}

		spaces, item, text := len(m[1]), m[2], m[3]
		if spaces == 0 {
			// Below a list that is indented, such a line starts a paragraph. Below "- a", it goes on with the item.
			open = open && bullet == 0
			bullet, hang, inCode = 0, 0, false
		}

		if inCode {
			item, text = "", item+text
		}

		start := indent + "// " + m[1]

		switch {
		case item != "":
			bullet, hang = spaces, spaces+utf8.RuneCountInString(item)
			rest := indent + "// " + strings.Repeat(" ", hang)
			found = append(found, paragraph{first: start + item, rest: rest})
		case spaces != hang:
			if open {
				found = found[:len(found)-1]
			}

			open, inCode = false, true

			continue
		case !open:
			found = append(found, paragraph{first: start, rest: start})
		}

		open, inCode = true, false
		last := &found[len(found)-1]
		last.end, last.text = i+1, append(last.text, text)
	}

	return found
}

// tooLong counts columns as lll does.
func tooLong(line string) bool {
	return utf8.RuneCountInString(strings.ReplaceAll(line, "\t", tab)) > maxColumns
}

// wrapLong returns the lines of a comment with each paragraph wrapped that has a line over the limit.
func wrapLong(lines []string, indent string) []string {
	wrapped := slices.Clone(lines)

	// From the last to the first, so that the index of each stays right.
	for _, p := range slices.Backward(paragraphs(lines, indent)) {
		start := p.end - len(p.text)
		if !slices.ContainsFunc(lines[start:p.end], tooLong) || slices.ContainsFunc(p.text, fixedText.MatchString) {
			continue
		}

		statements := "package p\nfunc _() {\n" + strings.Join(p.text, "\n") + "\n}"
		if _, err := parser.ParseFile(token.NewFileSet(), "", statements, 0); err == nil {
			continue // code that someone commented out
		}

		if text := p.wrap(); text != nil {
			next := slices.Concat(wrapped[:start], text, wrapped[p.end:])
			if slices.Equal(docWords(next), docWords(wrapped)) {
				wrapped = next
			}
		}
	}

	return wrapped
}
