// Package repotest holds a repository to rules that a tool can count, with checks that fail go test. Call each check
// you want from a test at the repository's root:
//
//	// unshown counts the messages in each file that no test shows yet.
//	var unshown = map[string]int{"cmd/feed/main.go": 3}
//
//	func TestShown(t *testing.T) { repotest.Shown(t, unshown) }
//	func TestStyle(t *testing.T) { repotest.Style(t) }
//
// A failure says how to fix it, as this one from [Shown] does:
//
//	order/order.go:31: "no order %d"
//	Show each new message in a test, with package capture, or end its line with //prose:internal if no user sees it.
//
// The tests must sit at the root, since a check reads only the directory of its test and those below.
//
// [Style] runs a command, so your go.mod needs a tool line for it:
//
//	tool github.com/fwilkerson/jig/cmd/style
package repotest

import (
	"bytes"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fwilkerson/jig/internal/gocmd"
)

const jigModule = "github.com/fwilkerson/jig"

// Style fails t when go tool style finds a problem in your Go files. The doc of cmd/style lists the rules.
func Style(t testing.TB) {
	t.Helper()
	watchFiles()

	const tool = jigModule + "/cmd/style"
	var out, stderr bytes.Buffer
	cmd := gocmd.Command("", "tool", tool, "-l", ".")
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()
	switch {
	case strings.Contains(stderr.String(), "no such tool"):
		// go get -tool would also upgrade the jig module.
		t.Errorf("%sRun go mod edit -tool=%s to add it.", &stderr, tool)
	case err != nil:
		t.Errorf("go tool style -l .: %v\n%s%s\nRun go tool style . to fix the formatting, the blank lines and the "+
			"order. Fix a wide line by hand.", err, &out, &stderr)
	}
}

// watchFiles has go test run the test again once a file changes. go test repeats an old pass from its cache until a
// file or directory that the test itself read has changed, and does not see what a command such as go tool style
// reads. So watchFiles reads each directory that is not hidden.
func watchFiles() {
	_ = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if isHidden := path != "." && strings.HasPrefix(d.Name(), "."); isHidden && d.IsDir() {
			return filepath.SkipDir
		}

		return err
	})
}
