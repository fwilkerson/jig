package jig_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/fwilkerson/jig/internal/style"
)

// TestGoCommands fails when a check of repotest, or a package that the check uses, starts a command without package
// gocmd. Package gocmd passes on go test's -trimpath.
func TestGoCommands(t *testing.T) {
	for _, dir := range []string{"repotest", "internal/prose", "internal/style"} {
		err := style.Walk(dir, func(path string, src []byte) error {
			if !strings.HasSuffix(path, "_test.go") && bytes.Contains(src, []byte(`"os/exec"`)) {
				t.Errorf("%s imports os/exec, and a go command it starts loses go test's -trimpath. "+
					"Call gocmd.Command.", path)
			}

			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestGoFiles fails on a call of filepath.Glob with a pattern such as *.go, which also returns an editor's lock,
// .#order.go. It reads one line at a time, so it misses a pattern held in a variable, and a directory walk.
func TestGoFiles(t *testing.T) {
	glob := regexp.MustCompile(`filepath\.Glob\(.*\.go"`)
	err := style.Walk(".", func(path string, src []byte) error {
		if glob.Match(src) {
			t.Errorf("%s globs for Go files. Call style.Files, which leaves out those that go test ignores.", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestListsRoot fails where a test of a package below the root lists the root, such as with os.DirFS. The list holds
// .git, and each git command changes the time of .git, so go test would run the package again. TestListsRoot misses a
// root that a variable holds.
func TestListsRoot(t *testing.T) {
	list := regexp.MustCompile(`(DirFS|ReadDir|Open|Walk|WalkDir|Files)\(` +
		`("\.\.(/\.\.)*"[,)]|filepath\.Join\("\.\."(, "\.\.")*\))`)
	err := style.Walk(".", func(path string, src []byte) error {
		if list.Match(src) {
			t.Errorf("%s lists the repository's root, .git included, so each git command runs its tests again. "+
				"List the root as checkout in cmd/style does.", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPositions(t *testing.T) {
	err := style.Walk(".", func(path string, src []byte) error {
		// The + keeps this file from holding the text that the test fails on.
		if bytes.Contains(src, []byte("fset"+".Position(")) {
			t.Errorf("%s calls Position, which a //line directive can send past the end of the file. "+
				"Call PositionFor(pos, false).", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
