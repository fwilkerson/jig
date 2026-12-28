// Command tryrelease tries a published version of jig as its user does. In a new project, jig init sets that version
// up, jig fix puts a file in order, and jig check passes. jig release runs it through the mise task try-release:
//
//	$ mise run try-release v0.4.0
//	jig v0.4.0 sets a project up, puts a file in order, and passes its check.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	log.SetFlags(0)

	if len(os.Args) != 2 {
		log.Fatal("usage: mise run try-release <version>")
	}

	version := os.Args[1]

	dir, err := os.MkdirTemp("", "jig-try-")
	if err != nil {
		log.Fatal(err)
	}

	err = try(dir, version, func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "GOWORK=off")

		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w\n%s", strings.Join(cmd.Args, " "), err, out)
		}

		return nil
	})
	if err != nil {
		log.Fatalf("jig %s does not work in a new project, which is in %s: %v", version, dir, err)
	}

	if err := os.RemoveAll(dir); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("jig %s sets a project up, puts a file in order, and passes its check.\n", version)
}

const (
	jig = "github.com/fwilkerson/jig"

	unsorted = "package main\n\nfunc total() int { return 3 }\n\nfunc main() { println(total()) }\n"
	sorted   = "package main\n\nfunc main() { println(total()) }\n\nfunc total() int { return 3 }\n"
)

// try sets up a project in dir with a version of jig, and checks that jig works there. It calls run for each command,
// which returns an error if the command fails.
func try(dir, version string, run func(name string, args ...string) error) error {
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(unsorted), 0o600); err != nil {
		return err
	}

	for _, args := range [][]string{
		{"git", "init", "--quiet"},
		{"go", "mod", "init", "example.com/shop"},
		{"go", "run", jig + "@" + version, "init"},
		{"go", "tool", "jig", "fix"},
		{"go", "tool", "jig", "check"},
	} {
		if err := run(args[0], args[1:]...); err != nil {
			return err
		}
	}

	if got, err := os.ReadFile(file); err != nil || string(got) != sorted {
		return errors.Join(err, fmt.Errorf("jig fix left main.go as\n%s\nwant\n%s", got, sorted))
	}

	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err == nil && !strings.Contains(string(mod), jig+" "+version) {
		err = fmt.Errorf("jig init did not put %s in go.mod:\n%s", version, mod)
	}

	return err
}
