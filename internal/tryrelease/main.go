// Command tryrelease tries a published version of jig as its user does. In a new project, the command in README.md sets
// that version up, from a Go that is older than jig needs and that may not fetch a newer one. Then jig fix puts a file
// in order, and jig check passes. jig release runs it at the root of jig, through the mise task try-release:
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
	"regexp"
	"strings"
)

func main() {
	log.SetFlags(0)

	if len(os.Args) != 2 {
		log.Fatal("usage: mise run try-release <version>")
	}

	version := os.Args[1]

	readme, err := os.ReadFile("README.md")
	if err != nil {
		log.Fatal(err)
	}

	dir, err := os.MkdirTemp("", "jig-try-")
	if err != nil {
		log.Fatal(err)
	}

	err = try(dir, version, string(readme), func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		// Without the last, a go that PATH has before mise's shims would run in place of the old one.
		cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "MISE_ACTIVATE_AGGRESSIVE=1")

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

	// oldGo is too old for jig v0.7.1 and later, so the command in README.md has to fetch a newer Go.
	oldGo = "go@1.27.2"

	unsorted = "package main\n\nfunc total() int { return 3 }\n\nfunc main() { println(total()) }\n"
	sorted   = "package main\n\nfunc main() { println(total()) }\n\nfunc total() int { return 3 }\n"
)

// setUp matches the command in the README that sets a project up and upgrades jig.
var setUp = regexp.MustCompile("(?m)^.*" + regexp.QuoteMeta(jig) + "@latest init$")

// try sets up a project in dir with a version of jig, by the command in readme, and checks that jig works there. It
// calls run for each command, which returns an error if the command fails.
func try(dir, version, readme string, run func(name string, args ...string) error) error {
	command := setUp.FindString(readme)
	if command == "" {
		return errors.New("README.md has no line that ends in " + jig + "@latest init")
	}

	command = strings.Replace(command, "@latest", "@"+version, 1)

	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(unsorted), 0o600); err != nil {
		return err
	}

	for _, args := range [][]string{
		{"git", "init", "--quiet"},
		{"mise", "exec", oldGo, "--", "go", "mod", "init", "example.com/shop"},
		{"mise", "exec", oldGo, "--", "sh", "-c", command},
		{"mise", "exec", "--", "go", "tool", "jig", "fix"},
		{"mise", "run", "check"},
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
