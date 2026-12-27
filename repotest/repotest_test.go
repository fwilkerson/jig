package repotest

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/fwilkerson/jig/capture"
)

// shownTest is the root test of a module that calls Shown.
const shownTest = "package shop\n\nimport (\n\t\"testing\"\n\n\t\"" + jigModule + "/repotest\"\n)\n\n" +
	"func TestShown(t *testing.T) { repotest.Shown(t, nil) }\n"

// recorder is a testing.TB that keeps each failure, for a test of what a check reports.
type recorder struct {
	testing.TB

	lines, logs []string
}

// TestBrokenModule runs Shown on a go.mod that go refuses.
func TestBrokenModule(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, ".", "go.mod", "modul example.com/shop\n")
	got := failures(func(t testing.TB) { Shown(t, nil) })
	if len(got) != 1 {
		t.Errorf("Shown reported %q, want one problem", got)
	}

	capture.Text(t, "a go.mod that go refuses", strings.Join(got, "\n"))
}

// TestShownGoneSubtest holds that Shown does not report the capture of a subtest that is gone, nor those that the
// module's own go test wrote. A run of one subtest then keeps each capture.
func TestShownGoneSubtest(t *testing.T) {
	t.Chdir(newModule(t))
	write(t, ".", "order/order_test.go", `package order

import (
	"fmt"
	"testing"

	"github.com/fwilkerson/jig/capture"
)

func TestCart(t *testing.T) {
	for _, tc := range []struct{ name string }{{"an empty cart"}, {"a user's cart"}} {
		t.Run(tc.name, func(t *testing.T) { capture.Text(t, "a state", "Hi") })
	}

	t.Run("pickup", func(t *testing.T) {
		t.Run("a late order", func(t *testing.T) { capture.Text(t, "a state", "Hi") })
	})
}

func TestCount(t *testing.T) {
	for n := range 2 {
		t.Run(fmt.Sprintf("%d items", n), func(t *testing.T) { capture.Text(t, "a state", "Hi") })
	}
}
`)
	goTest := func(pattern string) {
		t.Helper()
		if out, err := exec.Command("go", "test", "-run", pattern, "./order").CombinedOutput(); err != nil {
			t.Fatalf("go test -run %s ./order: %v\n%s", pattern, err, out)
		}
	}

	goTest(".")
	const gone = "order/testdata/shown/TestCart/gone.txtar"
	write(t, ".", gone, "TestCart/gone shows each state below.\n-- a state --\nHi\n")
	all := captures(t)
	goTest("TestCart/an_empty_cart")
	if diff := cmp.Diff(all, captures(t)); diff != "" {
		t.Errorf("a run of one subtest changed the captures (-before +after):\n%s", diff)
	}

	if got := failures(func(t testing.TB) { Shown(t, nil) }); len(got) > 0 {
		t.Errorf("Shown reported %q, want nothing while TestCart and TestCount exist", got)
	}
}

// TestShownKeepsFlags holds that Shown finds a test that only a flag of go test builds, with that flag or without. It
// then reports the capture of a test that is gone, and none of the tagged test's subtests.
func TestShownKeepsFlags(t *testing.T) {
	t.Chdir(newModule(t))
	write(t, ".", "style_test.go", shownTest)
	write(t, ".", "order/tag_test.go", "//go:build integration\n\npackage order\n\nimport \"testing\"\n\n"+
		"func TestTag(t *testing.T) { t.Run(\"live\", func(t *testing.T) {}) }\n")
	const gone, kept = "order/testdata/shown/TestGone/live.txtar", "order/testdata/shown/TestTag/gone.txtar"
	write(t, ".", gone, "TestGone/live shows each state below.\n-- a state --\nHi\n")
	write(t, ".", kept, "TestTag/gone shows each state below.\n-- a state --\nHi\n")
	for _, tags := range []string{"", "integration"} {
		out, err := exec.Command("go", "test", "-count=1", "-tags", tags, ".").CombinedOutput()
		if err == nil || !strings.Contains(string(out), gone) || strings.Contains(string(out), kept) {
			t.Errorf("go test -tags %q . = %v\n%s\nwant a failure that names %s, and not %s",
				tags, err, out, gone, kept)
		}
	}
}

// TestShownLeftOutSubtest holds that Shown does not report the capture of a subtest that only another system runs.
func TestShownLeftOutSubtest(t *testing.T) {
	t.Chdir(newModule(t))
	write(t, ".", "order/os_test.go", `package order

import (
	"runtime"
	"testing"
)

func TestOS(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		if goos != runtime.GOOS {
			continue
		}

		t.Run(goos, func(t *testing.T) {})
	}
}
`)
	for _, goos := range []string{"linux", "darwin", "windows"} {
		write(t, ".", "order/testdata/shown/TestOS/"+goos+".txtar",
			"TestOS/"+goos+" shows each state below.\n-- a state --\nHi\n")
	}

	if got := failures(func(t testing.TB) { Shown(t, nil) }); len(got) > 0 {
		t.Errorf("Shown reported %q, want nothing while TestOS exists", got)
	}
}

// TestShownReports runs Shown on a module that holds a message no capture holds, and two captures whose test is gone.
func TestShownReports(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")
	write(t, root, "shop.go", "package shop\n\nimport \"fmt\"\n\n// Refund refunds.\n"+
		"func Refund(id int) error { return fmt.Errorf(\"no order %d\", id) }\n")
	write(t, root, "testdata/shown/TestGone.txtar", "TestGone shows each state below.\n-- a state --\nHi\n")
	write(t, root, "testdata/shown/TestGone/a_case.txtar",
		"TestGone/a_case shows each state below.\n-- a state --\nHi\n")
	t.Chdir(root)

	got := failures(func(t testing.TB) { Shown(t, nil) })
	if len(got) != 3 {
		t.Errorf("Shown reported %q, want two stale captures and a message", got)
	}

	capture.Text(t, "two stale captures, and a message no capture holds", strings.Join(got, "\n"))
}

// TestShownRunsNoTest holds that Shown starts no second run of a test. go test ./... runs the test at the same time,
// and the two could clash over a port or a file.
func TestShownRunsNoTest(t *testing.T) {
	t.Chdir(newModule(t))
	write(t, ".", "style_test.go", shownTest)
	write(t, ".", "order/order_test.go", `package order

import (
	"os"
	"testing"

	"github.com/fwilkerson/jig/capture"
)

func TestPort(t *testing.T) {
	f, err := os.OpenFile("runs", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()
	if _, err := f.WriteString("run\n"); err != nil {
		t.Fatal(err)
	}

	t.Run("a case", func(t *testing.T) { capture.Text(t, "a state", "Hi") })
}
`)
	// The first run writes the capture, so that Shown has one to judge in the second.
	out, err := exec.Command("go", "test", "-count=1", "./order").CombinedOutput()
	if err != nil {
		t.Fatalf("go test ./order: %v\n%s", err, out)
	}

	if err := os.Remove("order/runs"); err != nil {
		t.Fatal(err)
	}

	out, err = exec.Command("go", "test", "-count=1", "./...").CombinedOutput()
	if err != nil {
		t.Errorf("go test ./...: %v\n%s", err, out)
	}

	runs, err := os.ReadFile("order/runs")
	if err != nil {
		t.Fatal(err)
	}

	if string(runs) != "run\n" {
		t.Errorf("go test ./... ran TestPort %d times, want once", strings.Count(string(runs), "run\n"))
	}
}

// TestShownZero holds that a held count of 0 passes, since the file then has no message that a capture lacks.
func TestShownZero(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, ".", "shop.go", "package shop\n")
	if got := failures(func(t testing.TB) { Shown(t, map[string]int{"shop.go": 0}) }); len(got) > 0 {
		t.Errorf("Shown reported %q, want nothing", got)
	}
}

// TestStyleReports runs Style with a stand-in for the go command, a script that prints what go tool style would.
func TestStyleReports(t *testing.T) {
	for _, tc := range []struct{ state, script string }{
		{"go tool style finds a problem",
			"echo 'order.go:16: the line breaks this rule: a blank line follows a closing brace'; exit 1"},
		{"go.mod names no style", `echo "go: no such tool \"$2\"" >&2; exit 2`},
	} {
		fakeGo(t, tc.script)
		got := failures(func(t testing.TB) { Style(t) })
		if len(got) != 1 {
			t.Errorf("%s: Style reported %q, want one failure", tc.state, got)
		}

		capture.Text(t, tc.state, strings.Join(got, "\n"))
	}
}

// TestStyleSeesEachEdit breaks a package's style after a pass. go test must not answer from its cache.
func TestStyleSeesEachEdit(t *testing.T) {
	root := newModule(t)
	write(t, root, "style_test.go", strings.ReplaceAll(shownTest, "Shown(t, nil)", "Style(t)"))
	write(t, root, "order/order.go", "package order\n\nfunc Total(a int) int { return a }\n")

	// go test caches no result that read a file changed in the last two seconds.
	hourAgo := time.Now().Add(-time.Hour)
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, _ error) error {
		return os.Chtimes(path, hourAgo, hourAgo)
	})
	if err != nil {
		t.Fatal(err)
	}

	goTest := func() (string, error) {
		cmd := exec.Command("go", "test", ".")
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	for range 2 {
		if out, err := goTest(); err != nil {
			t.Fatalf("go test on clean code: %v\n%s", err, out)
		}
	}

	write(t, root, "order/order.go", "package order\n\nfunc Total(a int) int { return  a }\n")
	if out, err := goTest(); err == nil || !strings.Contains(out, "order/order.go:1: ") {
		t.Errorf("go test = %v after an edit that breaks the style, want a failure:\n%s", err, out)
	}
}

func (r *recorder) Error(args ...any) { r.lines = append(r.lines, fmt.Sprint(args...)) }

func (r *recorder) Errorf(format string, args ...any) { r.Error(fmt.Sprintf(format, args...)) }

func (r *recorder) Fatal(args ...any) {
	r.Error(args...)
	runtime.Goexit()
}

func (r *recorder) Fatalf(format string, args ...any) { r.Fatal(fmt.Sprintf(format, args...)) }

func (*recorder) Helper() {}

// Logf keeps a log apart from the failures.
func (r *recorder) Logf(format string, args ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}

// captures returns the content of each capture of the package order, by path.
func captures(t *testing.T) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir("order/testdata/shown", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		body, err := os.ReadFile(path)
		got[filepath.ToSlash(path)] = string(body)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// failures returns what check reports. It runs check in a goroutine of its own, which Fatal ends.
func failures(check func(testing.TB)) []string {
	var r recorder
	var wg sync.WaitGroup
	wg.Go(func() { check(&r) })
	wg.Wait()
	return r.lines
}

// fakeGo puts a shell script in place of the go command until t ends.
func fakeGo(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	write(t, bin, "go", "#!/bin/sh\n"+script+"\n")
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin)
}

// newModule returns the directory of a new module that requires this one. Until t ends, the go command can run there.
func newModule(t *testing.T) string {
	t.Helper()
	jig, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	sum, err := os.ReadFile("../go.sum")
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	write(t, root, "go.sum", string(sum))
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27.2\n\n"+
		"require "+jigModule+" v0.0.0\n\nreplace "+jigModule+" => "+jig+"\n\n"+
		"tool "+jigModule+"/cmd/style\n")
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	return root
}

// write writes body to the file at path under root, and makes the directories above it.
func write(t *testing.T, root, path, body string) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
