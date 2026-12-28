package setup

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// systemPath lists where a system and Homebrew keep their commands. It is the same wherever a test runs, unlike PATH.
const systemPath = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"

// test runs go test in dir, and reports whether it passes. go answers from an earlier run if that run had the same
// binary, and if each variable that the test read is as it was. -trimpath keeps the path of the checkout out of the
// binary, and testEnv keeps out what differs from one shell to the next.
func (p project) test(dir string, args []string) (bool, error) {
	goroot, env, err := p.testEnv()
	if err != nil {
		return false, err
	}

	cmd := exec.Command(filepath.Join(goroot, "bin", "go"), append([]string{"test", "-trimpath"}, args...)...)
	cmd.Dir, cmd.Env = dir, env

	if p.show(cmd) {
		return true, nil
	}

	p.printf("\njig: tests see only a few of the variables that are set here. Set another that they need under [env] " +
		"in mise.toml.\nAnd the paths that runtime.Caller gives are not on disk, so tests have to find files from " +
		"their working directory.\n")

	return false, nil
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
	cmd.Env = append(cmd.Environ(), "PATH="+filepath.Dir(mise)+":"+systemPath)

	own := map[string]string{}
	if err := readJSON(&own, cmd); err != nil {
		return "", nil, err
	}

	path, err := p.testPath(own["PATH"])
	if err != nil {
		return "", nil, err
	}

	vars := map[string]string{"HOME": os.Getenv("HOME"), "MISE_DATA_DIR": miseData()}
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

// testPath takes the tools that only the developer's own config of mise names out of a PATH that mise made, and adds
// mise's shims, which run them. To answer from an earlier run, go resolves the links in each path that a test looked
// at, so dozens of directories cost seconds. And a new version of such a tool would have each test run again.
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

	return strings.Join(append(dirs, filepath.Join(miseData(), "shims")), ":"), nil
}

// Test runs go test with args as Check does, so that what passes here does not run again there. A path in args is from
// the working directory. Without args, it tests each package of the module.
func Test(args []string, out io.Writer) error {
	p, err := open(out)
	if err != nil {
		return err
	}

	dir := ""
	if len(args) == 0 {
		dir, args = p.root, []string{"./..."}
	}

	passes, err := p.test(dir, args)
	if err == nil && !passes {
		return ErrFound
	}

	return err
}

// miseData returns the directory in which mise keeps its tools.
func miseData() string {
	if dir := os.Getenv("MISE_DATA_DIR"); dir != "" {
		return dir
	}

	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(os.Getenv("HOME"), ".local", "share")
	}

	return filepath.Join(data, "mise")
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
