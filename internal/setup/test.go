package setup

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Test runs go test with args as Check does, so that what passes here does not run again there. A path in args is from
// the working directory. Without args, it tests each package of the module, and prints as Check does. Otherwise it
// prints what go test does.
//
// What jig has to say of a failure goes to stderr, since another program may read what go prints with -json.
func Test(args []string, out, stderr io.Writer, style Style) error {
	p, err := openForTools(out)
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return p.report([]check{testCheck}, stderr, style)
	}

	passes, err := p.test("", args, stderr)
	if err == nil && !passes {
		_, _ = fmt.Fprintf(stderr, "\n%s\n", testCheck.advice)
		return ErrFound
	}

	return err
}

// testCheck runs all tests of the module.
var testCheck = check{
	"go test",
	"jig: tests see only a few of the variables that are set here. Set another that they need under [env] in " +
		"mise.toml.\nAnd the paths that runtime.Caller gives are not on disk, so tests have to find files from their " +
		"working directory.",
	project.testsAll,
}

// systemPath lists where a system and Homebrew keep their commands. It is the same wherever a test runs, unlike PATH.
const systemPath = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"

// test runs go test in dir, and reports whether it passes. go answers from an earlier run if that run had the same
// binary, and if each variable that the test read is as it was. -trimpath keeps the path of the checkout out of the
// binary, and testEnv keeps out what differs from one shell to the next.
func (p project) test(dir string, args []string, stderr io.Writer) (bool, error) {
	goroot, env, err := p.testEnv()
	if err != nil {
		return false, err
	}

	cmd := exec.Command(filepath.Join(goroot, "bin", "go"), append([]string{"test", "-trimpath"}, args...)...)
	cmd.Dir, cmd.Env, cmd.Stderr = dir, env, stderr

	return p.runShown(cmd), nil
}

// testEnv returns the root of the go that the project uses, and the variables that its tests see.
func (p project) testEnv() (goroot string, env []string, err error) {
	mise, err := exec.LookPath("mise")
	if err != nil {
		return "", nil, errNoMise
	}

	// The shell may have another go first on its PATH than the one that mise picks for the project. mise exec also
	// trusts the config of a new clone, which mise env refuses.
	golang := map[string]string{}
	if err := readJSON(&golang, p.command(mise, "exec", "--", "go", "env", "-json", "GOROOT", "GOCACHE", "GOENV",
		"GOMODCACHE", "GOPATH")); err != nil {
		return "", nil, err
	}

	// The rest of the shell's variables are for a value in mise.toml that takes one, such as "{{env.SHOP_DB}}".
	cmd := p.command(mise, "env", "--json")
	cmd.Env = append(cmd.Environ(), "PATH="+filepath.Join(miseData(), "shims")+":"+filepath.Dir(mise)+":"+systemPath)

	own := map[string]string{}
	if err := readJSON(&own, cmd); err != nil {
		return "", nil, err
	}

	path, err := p.testPath(own["PATH"])
	if err != nil {
		return "", nil, err
	}

	vars := map[string]string{"HOME": os.Getenv("HOME"), "MISE_DATA_DIR": miseData()}

	// Without these, a shim would miss a config and the trust in it that are not where mise looks by itself.
	for name, from := range map[string][2]string{
		"MISE_CONFIG_DIR": {"XDG_CONFIG_HOME", ".config"},
		"MISE_STATE_DIR":  {"XDG_STATE_HOME", ".local/state"},
	} {
		if dir := miseDir(name, from[0], from[1]); dir != filepath.Join(os.Getenv("HOME"), from[1], "mise") {
			vars[name] = dir
		}
	}

	maps.Copy(vars, golang)
	maps.Copy(vars, own)              // a project can set each of the others itself
	vars["GOROOT"] = golang["GOROOT"] // where go.mod asks for a newer go, it is not mise's
	vars["PATH"] = path

	for name, value := range vars {
		env = append(env, name+"="+value)
	}

	// go goes by the order in which a test reads its variables too.
	slices.Sort(env)

	return golang["GOROOT"], env, nil
}

// testPath returns path, a PATH that mise made, without the directories of tools that the project's own mise config
// does not name. Those tools still run, through mise's shims, which are on PATH too.
//
// To answer from an earlier run, go resolves the links in each path that a test looked at, so dozens of directories
// cost seconds. And a new version of such a tool would have each test run again.
func (p project) testPath(path string) (string, error) {
	var tools map[string][]struct {
		Path string `json:"install_path"`
	}
	if err := readJSON(&tools, p.command("mise", "ls", "--local", "--json")); err != nil {
		return "", err
	}

	within := func(path, dir string) bool { return strings.HasPrefix(path+"/", dir+"/") }

	dirs := slices.DeleteFunc(filepath.SplitList(path), func(dir string) bool {
		for _, versions := range tools {
			for _, t := range versions {
				if within(dir, t.Path) {
					return false
				}
			}
		}

		return within(dir, filepath.Join(miseData(), "installs"))
	})

	return strings.Join(dirs, ":"), nil
}

// testsAll tests each package of the module, and reports whether all pass. It prints what go test does of those that
// fail.
func (p project) testsAll() bool {
	mod, err := p.goMod()
	if err != nil {
		p.printf("%v\n", err)
		return false
	}

	var printed bytes.Buffer

	run := p
	run.out = &printed

	passes, err := run.test(p.root, []string{"./..."}, &printed)
	if err != nil {
		p.printf("%v\n", err)
		return false
	}

	// go test -json would tell go's own lines from those of a test, but go does not count a pass with -json for a run
	// without it, such as jig test ./store. A test may print such a line too, but hardly one that names a package of
	// this module.
	passed := regexp.MustCompile(`(?m)^(ok  |\?   )\t` + regexp.QuoteMeta(mod.Module.Path) + `[/\t].*\n`)
	p.printf("%s", passed.ReplaceAll(printed.Bytes(), nil))

	return passes
}

// miseData returns the directory in which mise keeps its tools.
func miseData() string { return miseDir("MISE_DATA_DIR", "XDG_DATA_HOME", ".local/share") }

// miseDir returns the directory that the variable name gives mise, or xdg, or else the usual one in HOME.
func miseDir(name, xdg, usual string) string {
	home := cmp.Or(os.Getenv(xdg), filepath.Join(os.Getenv("HOME"), usual))
	return cmp.Or(os.Getenv(name), filepath.Join(home, "mise"))
}

// readJSON reads what cmd prints into v.
func readJSON(v any, cmd *exec.Cmd) error {
	out, err := output(cmd)
	if err != nil {
		return err
	}

	if err := json.Unmarshal([]byte(out), v); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(cmd.Args, " "), err)
	}

	return nil
}
