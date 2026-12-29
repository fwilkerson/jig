package setup

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/fwilkerson/jig/internal/prose"
)

// event is a line that go test -json prints.
type event struct {
	Time       string `json:",omitempty"`
	Action     string
	Package    string `json:",omitempty"`
	Test       string `json:",omitempty"`
	Output     string `json:",omitempty"`
	OutputType string `json:",omitempty"`
}

// lockedWriter lets go's stdout and stderr, which arrive at the same time, go to one writer.
type lockedWriter struct {
	*sync.Mutex

	io.Writer
}

// testEvents reads what go test -json prints, and prints what go test does without it. It writes each capture that
// the tests report.
//
// go runs with -v=false, so that the tests print what they do without -json. The events then hold that text, but for
// the escape character of a colour, which go drops.
type testEvents struct {
	project // whose out takes what go prints to stdout

	module     string
	args       testArgs
	hidesPass  bool             // whether to leave out the line of a package that passes too
	stderr     io.Writer        // for what go prints there without -json
	line       []byte           // the start of the next event
	packages   []*testedPackage // those that jig has not printed to the end, in the order in which go prints them
	hasStarted bool             // whether go told of any package
	err        error            // the first that kept jig from writing a capture
}

// testedPackage is a package whose tests run or have run.
type testedPackage struct {
	reports prose.Reports
	printed strings.Builder // what its tests printed, and jig has not yet, up to the last whole line
	line    string          // the start of the next line
	events  []byte          // where the user reads the events, those that hold line
	test    string          // the test that printed last
	ended   bool
	passed  bool
}

func (w lockedWriter) Write(b []byte) (int, error) {
	w.Lock()
	defer w.Unlock()

	return w.Writer.Write(b)
}

// Write takes a part of what go prints.
func (e *testEvents) Write(b []byte) (int, error) {
	e.line = append(e.line, b...)

	for {
		line, rest, found := bytes.Cut(e.line, []byte("\n"))
		if !found {
			return len(b), nil
		}

		e.read(append(slices.Clip(line), '\n'))
		e.line = rest
	}
}

// end prints what is left once go has ended.
func (e *testEvents) end(passes bool) {
	if len(e.line) > 0 {
		e.read(e.line)
	}

	for _, pkg := range e.packages {
		if !pkg.ended {
			e.endPackage(pkg, false)
		}
	}

	e.print()

	if !passes && e.hasStarted && e.args.namesPackages && !e.args.json && !e.args.fuzz {
		e.printf("FAIL\n") // which go prints below the packages, but for -json
	}
}

func (e *testEvents) endPackage(pkg *testedPackage, passed bool) {
	pkg.printed.WriteString(pkg.reports.Cut(pkg.line))
	pkg.line, pkg.ended, pkg.passed = "", true, passed

	if err := e.writeCaptures(pkg.reports); err != nil && e.err == nil {
		e.err = err
	}
}

// findOrAdd returns the package of that import path, and adds it where go tells of it for the first time.
func (e *testEvents) findOrAdd(path string) *testedPackage {
	for _, pkg := range e.packages {
		if pkg.reports.Package == path {
			return pkg
		}
	}

	pkg := &testedPackage{reports: prose.Reports{Package: path}}
	e.packages = append(e.packages, pkg)
	e.hasStarted = true

	return pkg
}

// packageDir returns the directory of a package of the module from its root, or false for any other package.
func (e *testEvents) packageDir(path string) (dir string, ok bool) {
	if dir, ok = strings.CutPrefix(path+"/", e.module+"/"); !ok {
		return "", false
	}

	dir = filepath.ToSlash(filepath.Clean(dir))
	info, err := os.Stat(e.path(dir))

	return dir, err == nil && info.IsDir() && filepath.IsLocal(dir) && e.inModule(dir)
}

// print prints the packages in the order in which they started, as go does. Of a package that passes, go shows only
// the last line, unless args ask for more.
func (e *testEvents) print() {
	for len(e.packages) > 0 {
		pkg := e.packages[0]
		if !pkg.ended && !e.args.showsPassed {
			return
		}

		text := pkg.printed.String()
		if pkg.passed && !e.args.showsPassed {
			text = text[strings.LastIndex(strings.TrimSuffix(text, "\n"), "\n")+1:]
		}

		if !pkg.passed || !e.hidesPass {
			e.printf("%s", text)
		}

		pkg.printed.Reset()

		if !pkg.ended {
			return
		}

		e.packages = e.packages[1:]
	}
}

// read takes one line that go printed.
func (e *testEvents) read(line []byte) {
	var ev event
	if err := json.Unmarshal(line, &ev); err != nil || ev.Action == "" {
		e.printf("%s", line) // such as what go prints before it runs a test
		return
	}

	if ev.Package == "" {
		if e.args.json {
			e.printf("%s", line)
		} else {
			_, _ = io.WriteString(e.stderr, ev.Output) // from a build
		}

		return
	}

	pkg := e.findOrAdd(ev.Package)

	switch {
	case ev.Action == "output" && e.args.json:
		e.printf("%s", pkg.cutEvents(ev, line))
	case ev.Action == "output":
		pkg.addOutput(ev, e.args.verbose)
	default:
		if e.args.json {
			e.printf("%s%s", pkg.events, line)
			pkg.events, pkg.line = nil, ""
		}

		if ev.Test == "" && slices.Contains([]string{"pass", "fail", "skip"}, ev.Action) {
			e.endPackage(pkg, ev.Action != "fail")
		}
	}

	e.print()
}

func (e *testEvents) writeCaptures(reports prose.Reports) error {
	if len(reports.Captures) == 0 {
		return nil
	}

	dir, ok := e.packageDir(reports.Package)
	if !ok {
		return nil
	}

	for name, body := range reports.Captures {
		if err := writeCapture(filepath.Join(e.path(dir), name), body); err != nil {
			return fmt.Errorf("could not write a capture: %w", err)
		}
	}

	return nil
}

// addOutput adds what ev printed to p.printed once its line is whole, without the reports in it.
func (p *testedPackage) addOutput(ev event, verbose bool) {
	// go test -json leaves out the line that go test -v prints where another test goes on.
	if verbose && ev.OutputType != "frame" && ev.Test != "" && ev.Test != p.test && p.line == "" {
		p.printed.WriteString("=== NAME  " + ev.Test + "\n")
	}

	p.test = ev.Test
	p.line += ev.Output

	if strings.HasSuffix(p.line, "\n") {
		p.printed.WriteString(p.reports.Cut(p.line))
		p.line = ""
	}
}

// cutEvents returns the events to print once ev, which go printed as printed, ends a line. They hold no report. go
// splits a long line into several events.
func (p *testedPackage) cutEvents(ev event, printed []byte) []byte {
	p.line += ev.Output
	p.events = append(p.events, printed...)

	if !strings.HasSuffix(p.line, "\n") {
		return nil
	}

	line, events := p.line, p.events
	p.line, p.events = "", nil

	rest := p.reports.Cut(line)
	if rest == line {
		return events
	}

	if rest == "" {
		return nil
	}

	ev.Output = rest
	events, _ = json.Marshal(ev) // it holds only strings

	return append(events, '\n')
}

// writeCapture writes a capture, unless it is right as it is.
func writeCapture(path string, body []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, body) {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	// A test of another package may read this file while jig writes it. Write a temporary file, then move it to path,
	// and that test sees the old text or the new, never half.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".capture-*")
	if err != nil {
		return err
	}

	_, err = tmp.Write(body)
	if err := cmp.Or(err, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}

	return os.Rename(tmp.Name(), path)
}
