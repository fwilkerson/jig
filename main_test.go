package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fwilkerson/jig/capture"
)

const (
	// unfixed is out of order, and has no blank line after its block.
	unfixed = "package main\n\nfunc total(items []int) int {\n\tsum := 0\n\tfor _, i := range items {\n\t\tsum += i\n\t}\n" +
		"\treturn sum\n}\n\nfunc Checkout() int { return total(nil) }\n"
	fixed = "package main\n\nfunc Checkout() int { return total(nil) }\n\nfunc total(items []int) int {\n\tsum := 0\n" +
		"\tfor _, i := range items {\n\t\tsum += i\n\t}\n\n\treturn sum\n}\n"
)

// repo is a git repository in a temporary directory, with a Go program that names this checkout as its jig.
type repo struct {
	*testing.T

	dir string
}

// TestCommit commits through git, lefthook and golangci-lint in a repository that jig init set up.
func TestCommit(t *testing.T) {
	r := newRepo(t)
	r.write("main.go", "package main\n\nfunc main() { println(Checkout()) }\n")
	r.write("cart.go", fixed)
	r.init()
	r.git("add", "-A")
	r.git("commit", "-m", "set up")

	t.Run("fixes a staged file", func(t *testing.T) {
		r := repo{t, r.dir}
		r.write("cart.go", unfixed)
		r.git("add", "cart.go")

		// Without a change to another file, the commit would be empty once the fix undoes this one.
		r.write("README.md", "# Shop\n")
		r.git("add", "README.md")
		r.git("commit", "-m", "cart")

		if got := r.git("show", "HEAD:cart.go"); got != fixed {
			t.Errorf("the commit holds\n%s\nwant\n%s", got, fixed)
		}

		if status := r.git("status", "--short"); status != "" {
			t.Errorf("git status shows %q after the commit, want nothing", status)
		}
	})

	for name, tc := range map[string]struct{ file, staged, all string }{
		"stops at a partly staged Go file": {"cart.go", unfixed, unfixed + "\nconst most = 9\n"},
		"stops at a partly staged Markdown file": {
			"README.md", "# Shop\n\n" + strings.Repeat("wide ", 30) + "\n", "# Shop\n\n" + strings.Repeat("wide ", 30) + "\n\nMore.\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := repo{t, r.dir}
			r.write(tc.file, tc.staged)
			r.git("add", tc.file)
			r.write(tc.file, tc.all)

			out, err := r.command("git", "commit", "-m", "part").CombinedOutput()
			if err == nil {
				t.Error("git commit made a commit, want none")
			}

			capture.Text(t, "a commit of a part of a file that jig has to fix", string(out))

			index := r.git("show", ":"+tc.file)
			if got := r.read(tc.file); got != tc.all || index != tc.staged {
				t.Errorf("the file holds\n%s\nand the index\n%s\nwant both as they were", got, index)
			}

			r.git("reset", "--hard")
		})
	}

	t.Run("keeps the index right for a commit of named files", func(t *testing.T) {
		r := repo{t, r.dir}
		r.write("cart.go", unfixed+"\nfunc Most() int { return 9 }\n")

		out, err := r.command("git", "commit", "-m", "most", "cart.go").CombinedOutput()
		if err == nil {
			t.Error("git commit made a commit, want none")
		}

		capture.Text(t, "a commit of a file by name that jig has to fix", string(out))
		r.git("commit", "-m", "most", "cart.go")

		if status := r.git("status", "--short"); status != "" {
			t.Errorf("git status shows %q after the second commit, want nothing", status)
		}
	})

	t.Run("stops at an ignored error", func(t *testing.T) {
		r := repo{t, r.dir}
		r.write("save.go", "package main\n\nimport \"os\"\n\nfunc init() {\n\tos.WriteFile(\"x\", nil, 0o600)\n}\n")
		r.git("add", "save.go")

		out, err := r.command("git", "commit", "-m", "save").CombinedOutput()
		if err == nil || !strings.Contains(string(out), "save.go:6:") {
			t.Errorf("git commit = %v, want a failure that names save.go:6:\n%s", err, out)
		}
	})
}

// TestInit runs jig init in a repository with a setup of its own, and again once jig's part of it is out of date.
func TestInit(t *testing.T) {
	r := newRepo(t)
	own := map[string]string{
		".golangci.yml":         "version: \"2\"\nlinters:\n  default: none\n  enable: [misspell]\n",
		".git/hooks/pre-commit": "#!/bin/sh\necho my own hook\n",
		".rumdl.toml":           "[global]\nline-length = 80\n",
		"lefthook.yml":          "pre-commit:\n  jobs:\n    - run: echo my own job\n",
		"mise.toml":             "[tasks.check]\nrun = \"echo my own check\"\n",
	}

	r.write("main.go", "package main\n\nfunc main() {}\n")

	for name, text := range own {
		r.write(name, text)
	}

	out := r.init()
	capture.Text(t, "a repository with a setup of its own", "$ go tool jig init\n"+out)

	const shared = ".config/jig/golangci.yml"

	config := r.read(shared)
	r.write(shared, strings.Replace(config, "line-length: 120", "line-length: 100", 1))

	out, err := r.jig("check")
	if err == nil || !strings.Contains(out, shared) {
		t.Errorf("jig check = %v with an old %s, want a failure that names it:\n%s", err, shared, out)
	}

	r.init()

	if got := r.read(shared); got != config {
		t.Errorf("jig init left %s as\n%s\nwant\n%s", shared, got, config)
	}

	out = r.init()
	if !strings.Contains(out, "Nothing to write") {
		t.Errorf("jig init wrote files again:\n%s", out)
	}

	for name, text := range own {
		if got := r.read(name); got != text {
			t.Errorf("jig init changed %s to\n%s\nwant\n%s", name, got, text)
		}
	}
}

// TestMain has the test binary stand in for the command where a test asks for it, so that a test runs what it built.
func TestMain(m *testing.M) {
	if os.Getenv("RUN_JIG") != "" {
		main()
		return
	}

	os.Exit(m.Run())
}

func TestSort(t *testing.T) {
	const (
		unsorted    = "package cart\n\nfunc parse() {}\n\nfunc Checkout() {}\n"
		sorted      = "package cart\n\nfunc Checkout() {}\n\nfunc parse() {}\n"
		loneComment = "package cart\n\nfunc parse() {}\n\n// Helpers.\n\nfunc Checkout() {}\n"
	)

	for _, tc := range []struct {
		state     string
		args      []string
		src, want string
		fails     bool
	}{
		{"a list of a file out of order", []string{"sort", "-l"}, unsorted, unsorted, true},
		{"a fix of a file out of order", []string{"sort"}, unsorted, sorted, false},
		{"a comment that stands alone", []string{"sort", "cart.go"}, loneComment, loneComment, true},
	} {
		r := repo{t, t.TempDir()}
		r.write("cart.go", tc.src)

		out, err := r.jig(tc.args...)
		capture.Text(t, tc.state, "$ go tool jig "+strings.Join(tc.args, " ")+"\n"+out)

		if got := r.read("cart.go"); (err != nil) != tc.fails || got != tc.want {
			t.Errorf("%s: jig returned %v and left\n%s\nwant failure = %t and\n%s", tc.state, err, got, tc.fails, tc.want)
		}
	}
}

func TestStrings(t *testing.T) {
	r := repo{t, t.TempDir()}
	r.write("go.mod", "module example.com/shop\n\ngo 1.27\n")
	r.write("shop.go", "package shop\n\nimport \"errors\"\n\nvar errClosed, errEmpty = errors.New(\"closed today\"), "+
		"errors.New(\"your bag is empty\")\n")
	r.write("testdata/shown/TestGone.txtar", "TestGone shows each state below.\n-- a state --\nclosed today\n")

	out, err := r.jig("strings")
	if err != nil {
		t.Errorf("jig strings = %v, want no failure over a message in no capture", err)
	}

	capture.Text(t, "a message in a capture whose test is gone, and one in no capture", "$ go tool jig strings\n"+out)
}

func TestUsage(t *testing.T) {
	out, err := repo{t, t.TempDir()}.jig("chekc")
	if err == nil {
		t.Error("jig chekc passed, want a failure")
	}

	capture.Text(t, "a command that jig does not have", "$ go tool jig chekc\n"+out)
}

func (r repo) command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = r.dir

	return cmd
}

// git runs a git command that must pass, and returns what it prints.
func (r repo) git(args ...string) string {
	r.Helper()

	out, err := r.command("git", args...).CombinedOutput()
	if err != nil {
		r.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}

	return string(out)
}

// init runs jig init, which must pass, and returns what it prints.
func (r repo) init() string {
	r.Helper()

	out, err := r.jig("init")
	if err != nil {
		r.Fatalf("jig init: %v\n%s", err, out)
	}

	return out
}

// jig runs the command, and returns what it prints.
func (r repo) jig(args ...string) (string, error) {
	r.Helper()

	self, err := os.Executable()
	if err != nil {
		r.Fatal(err)
	}

	cmd := r.command(self, args...)
	cmd.Env = append(cmd.Environ(), "RUN_JIG=1")
	out, err := cmd.CombinedOutput()

	return string(out), err
}

func (r repo) read(name string) string {
	r.Helper()

	body, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil {
		r.Fatal(err)
	}

	return string(body)
}

func (r repo) write(name, body string) {
	r.Helper()

	path := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		r.Fatal(err)
	}
}

func newRepo(t *testing.T) repo {
	t.Helper()

	if _, err := exec.LookPath("mise"); err != nil {
		t.Skip("mise is not on PATH")
	}

	jig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	// git gives its hooks variables that name the repository of the commit, and a test may run in one.
	for _, v := range os.Environ() {
		if name, value, _ := strings.Cut(v, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, value) // which brings it back after the test
			_ = os.Unsetenv(name)
		}
	}

	t.Setenv("GOWORK", "off")
	t.Setenv("LEFTHOOK_OUTPUT", "execution_out") // without the times

	r := repo{t, t.TempDir()}
	r.write("go.mod", "module example.com/shop\n\ngo 1.27.2\n\nreplace github.com/fwilkerson/jig => "+jig+"\n")

	// With this project's lock file, mise has nothing to look up on the network.
	lock, err := os.ReadFile(".config/mise/mise.lock")
	if err != nil {
		t.Fatal(err)
	}

	r.write(".config/mise/mise.lock", string(lock))
	r.git("init", "-q")
	r.git("config", "user.name", "Ada")
	r.git("config", "user.email", "ada@example.com")

	return r
}
