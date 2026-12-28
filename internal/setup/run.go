package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/fwilkerson/jig/internal/order"
)

// ErrFound says that a check found something, which it has printed.
var ErrFound = errors.New("found a problem")

// Check runs each check on the whole project that the working directory is in, and changes nothing. The checks run at
// the same time. Check then prints what those that failed found, or one line if none did.
func Check(out io.Writer) error {
	p, err := open(out)
	if err != nil {
		return err
	}

	if _, err := exec.LookPath("mise"); err != nil {
		return errNoMise // which each check would say in its own words
	}

	all, err := p.all()
	if err != nil {
		return err
	}

	stale, err := p.stale()
	if err != nil {
		return err
	}

	checks := p.checks(all, stale)
	printed := make([]bytes.Buffer, len(checks))
	passed := make([]bool, len(checks))

	var running sync.WaitGroup

	for i, c := range checks {
		running.Go(func() {
			own := p
			own.out = &printed[i]
			passed[i] = c.passes(own)
		})
	}

	running.Wait()

	var failed []string

	for i, c := range checks {
		if !passed[i] {
			failed = append(failed, c.name)

			p.printf("%s", &printed[i])
		}
	}

	if len(failed) > 0 {
		p.printf("\njig: these found a problem: %s. Run go tool jig fix to fix what a tool can.\n",
			strings.Join(slices.Compact(failed), ", "))

		return ErrFound
	}

	p.printf("jig: every check passed.\n")

	return nil
}

// Fix fixes what a tool can in the files named, or in the whole project if there are none. It does not say what is
// left, which Check does.
func Fix(names []string, out io.Writer) error {
	p, err := open(out)
	if err != nil {
		return err
	}

	if len(names) == 0 {
		all, err := p.all()
		if err != nil {
			return err
		}

		_ = p.tidy() // what fails here, Check shows

		return p.fix(all)
	}

	// A link may lead to the project, and the file may be named without it.
	root, err := filepath.EvalSymlinks(p.root)
	if err != nil {
		return err
	}

	var files []string

	for _, name := range names {
		full, err := filepath.Abs(name)
		if err != nil {
			return err
		}

		if full, err = filepath.EvalSymlinks(full); err != nil {
			return err
		}

		rel, err := filepath.Rel(root, full)
		if err != nil || !filepath.IsLocal(rel) {
			return fmt.Errorf("%s is not in %s", name, p.root)
		}

		files = append(files, filepath.ToSlash(rel))
	}

	s := p.pick(files)
	siblings := p.readSiblings(s)

	if err := p.fix(s); err != nil {
		return err
	}

	return p.write(siblings)
}

// check is one of the checks that Check runs. It prints to the project's out, which is its own.
type check struct {
	name   string
	passes func(project) bool
}

// selection is what a command works on, by paths from the project's root.
type selection struct {
	goFiles  []string // the files to sort
	packages []string // the packages to lint, as go names them
	markdown []string
}

// all selects the whole project.
func (p project) all() (selection, error) {
	// rumdl would find the Markdown files itself, but a list of files to exclude in the project's config takes the
	// place of the one in jig's, and testdata would no longer be in it.
	names, err := p.output("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return selection{}, err
	}

	s := selection{packages: []string{"./..."}, markdown: p.pick(split(names)).markdown}
	err = order.Walk(p.root, func(path string, _ []byte) error {
		rel, err := filepath.Rel(p.root, path)
		s.goFiles = append(s.goFiles, filepath.ToSlash(rel))

		return err
	})

	return s, err
}

// checks returns what Check runs, in the order in which it prints what they find. The tests come first, since they can
// print a lot. An agent that sees only the end, as kiln shows it, then still sees what the others found.
func (p project) checks(all selection, stale []string) []check {
	checks := []check{
		{"go test", project.testsAll},
		{"jig init", func(p project) bool {
			for _, path := range stale {
				p.printf("%s is not as this version of jig writes it. Run go tool jig init.\n", path)
			}

			return len(stale) == 0
		}},
		{"go mod tidy", func(p project) bool { return p.passes("go", "mod", "tidy", "-diff") }},
		{"jig sort", func(p project) bool { return p.sorted(all.goFiles) }},
	}

	for _, config := range p.lintConfigs() {
		checks = append(checks, check{"golangci-lint", func(p project) bool {
			return p.passes("mise", append(lintArgs(config), all.packages...)...)
		}})
	}

	return append(checks, check{"rumdl", func(p project) bool { return p.rumdl("check", all.markdown) }})
}

// fix has each tool fix what it can. What one of them did may give another more to do, so it goes on until nothing
// changes. The tools report what they could not fix, and one that fails does so again in a check, so fix does not say.
func (p project) fix(s selection) error {
	if len(s.markdown) > 0 {
		_ = p.command("mise", p.rumdlArgs("fmt", s.markdown)...).Run()
	}

	before := p.read(s.goFiles)

	for range 5 {
		if err := p.sort(s.goFiles); err != nil {
			return err
		}

		if len(s.packages) > 0 {
			args := append(lintArgs(golangciConfig), "--fix")
			_ = p.command("mise", append(args, s.packages...)...).Run()
		}

		after := p.read(s.goFiles)
		if maps.Equal(before, after) {
			break
		}

		before = after
	}

	return nil
}

// inModule reports whether no go.mod lies between dir and the root.
func (p project) inModule(dir string) bool {
	for ; dir != "."; dir = path.Dir(dir) {
		if p.find([]string{dir + "/go.mod"}) != "" {
			return false
		}
	}

	return true
}

// lintConfigs returns the configs to run golangci-lint with, each in a run of its own, since it cannot join two.
func (p project) lintConfigs() []string {
	if own := p.find(golangciNames); own != "" {
		return []string{golangciConfig, own}
	}

	return []string{golangciConfig}
}

// lintsFiles runs golangci-lint on packages, prints what it finds in files, and reports whether that is nothing. It
// leaves out what is in the other files of a package, since a commit neither holds nor fixes them. An error of the
// compiler stays, as golangci-lint then sees no other problem.
func (p project) lintsFiles(packages, files []string) (bool, error) {
	if len(packages) == 0 {
		return true, nil
	}

	report, err := os.CreateTemp("", "jig-lint-*.json")
	if err != nil {
		return false, err
	}

	_ = report.Close()

	defer os.Remove(report.Name())

	passes := true

	for _, config := range p.lintConfigs() {
		// golangci-lint writes no report if it fails early, and the one of the config before would still be there.
		if err := os.Truncate(report.Name(), 0); err != nil {
			return false, err
		}

		args := append(lintArgs(config), "--output.json.path", report.Name())
		_, runErr := p.output("mise", append(args, packages...)...)

		body, err := os.ReadFile(report.Name())
		if err != nil {
			return false, err
		}

		var found struct {
			Issues []struct {
				FromLinter, Text string
				SourceLines      []string
				Pos              token.Position
			}
		}

		// It exits with 1 when it has found something, and with another number when it could not look.
		exit, _ := errors.AsType[*exec.ExitError](runErr)
		if runErr != nil && (exit == nil || exit.ExitCode() != 1) || json.Unmarshal(body, &found) != nil {
			return false, fmt.Errorf("golangci-lint could not check the commit: %w", runErr)
		}

		for _, issue := range found.Issues {
			if issue.FromLinter != "typecheck" && !slices.Contains(files, filepath.ToSlash(issue.Pos.Filename)) {
				continue
			}

			p.printf("%s: %s (%s)\n", issue.Pos, issue.Text, issue.FromLinter)

			for _, line := range issue.SourceLines {
				p.printf("%s\n", line)
			}

			passes = false
		}
	}

	return passes, nil
}

// passes runs a command in the root, shows what it prints, and reports whether it exits with 0.
func (p project) passes(name string, args ...string) bool {
	return p.runShown(p.command(name, args...))
}

// pick selects those of files that jig holds to its rules. That leaves out a generated file, a link, and each file of
// a directory that go ignores, such as testdata.
func (p project) pick(files []string) selection {
	var s selection

	for _, name := range files {
		if info, err := os.Lstat(p.path(name)); err != nil || !info.Mode().IsRegular() {
			continue
		}

		switch path.Ext(name) {
		case ".md", ".markdown":
			if !slices.ContainsFunc(strings.Split(name, "/"), func(dir string) bool {
				return dir == "testdata" || dir == "vendor"
			}) {
				s.markdown = append(s.markdown, name)
			}
		case ".go":
			if slices.ContainsFunc(strings.Split(name, "/"), order.Skips) ||
				order.Generated([]byte(p.read([]string{name})[name])) {
				continue
			}

			s.goFiles = append(s.goFiles, name)

			// golangci-lint refuses a package of another module, and one whose files all need another system or tag.
			dir := path.Dir(name)
			_, err := build.ImportDir(p.path(dir), 0)
			_, isEmpty := errors.AsType[*build.NoGoError](err)

			if pkg := "./" + dir; p.inModule(dir) && !isEmpty && !slices.Contains(s.packages, pkg) {
				s.packages = append(s.packages, pkg)
			}
		}
	}

	return s
}

// readSiblings returns the content of the other Go files in the packages of s. golangci-lint fixes a whole package, so
// the caller writes these back after a fix.
func (p project) readSiblings(s selection) map[string]string {
	var names []string

	for _, pkg := range s.packages {
		dir := strings.TrimPrefix(pkg, "./")
		for _, file := range order.Files(p.path(dir), "*.go") {
			if name := path.Join(dir, filepath.Base(file)); !slices.Contains(s.goFiles, name) {
				names = append(names, name)
			}
		}
	}

	return p.read(names)
}

// rumdl reports whether rumdl passes on paths.
func (p project) rumdl(command string, paths []string) bool {
	return len(paths) == 0 || p.passes("mise", p.rumdlArgs(command, paths)...)
}

func (p project) rumdlArgs(command string, paths []string) []string {
	// rumdl finds the project's own config by itself. It holds jig's rules only if it extends them.
	config := []string{"--config", rumdlConfig}
	if p.mentions(p.find(rumdlNames), rumdlConfig) {
		config = nil
	}

	return slices.Concat([]string{"exec", "--", "rumdl", command, "--quiet"}, config, []string{"--"}, paths)
}

// runShown runs a command, shows what it prints, and reports whether it exits with 0.
func (p project) runShown(cmd *exec.Cmd) bool {
	cmd.Stdout = p.out
	if cmd.Stderr == nil {
		cmd.Stderr = p.out
	}

	err := cmd.Run()
	if _, ran := errors.AsType[*exec.ExitError](err); err != nil && !ran {
		p.printf("%v\n", err)
	}

	return err == nil
}

// sort puts each file in order.
func (p project) sort(names []string) error {
	for name, src := range p.read(names) {
		sorted, _, err := order.Sort(name, []byte(src))
		if err != nil {
			return err
		}

		if err := p.write(map[string]string{name: string(sorted)}); err != nil {
			return err
		}
	}

	return nil
}

// sorted prints each file that is out of order, and reports whether there is none.
func (p project) sorted(names []string) bool {
	passes := true

	src := p.read(names)
	for _, name := range names {
		_, problem, err := order.Sort(name, []byte(src[name]))
		switch {
		case err != nil:
			p.printf("%v\n", err)
		case problem != nil:
			p.printf("%s:%d: %s\n", name, problem.Line, problem.Msg)
		default:
			continue
		}

		passes = false
	}

	return passes
}

// write writes each file whose content is not the one given.
func (p project) write(content map[string]string) error {
	now := p.read(slices.Collect(maps.Keys(content)))
	for name, text := range content {
		if now[name] == text {
			continue
		}

		if err := os.WriteFile(p.path(name), []byte(text), 0o644); err != nil {
			return fmt.Errorf("could not write %s: %w", name, err)
		}
	}

	return nil
}

// lintArgs starts a golangci-lint command. The flags hold whatever the config says, since lintsFiles reads the output.
func lintArgs(config string) []string {
	return []string{
		"exec", "--", "golangci-lint", "run", "--config", config,
		"--issues-exit-code=1", "--path-mode=", "--path-prefix=", "--show-stats=false",
		// Without this, golangci-lint fails while another run of it goes on. They can share its cache, which is a fork
		// of Go's build cache, made for many processes at once.
		"--allow-parallel-runners",
	}
}
