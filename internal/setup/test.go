package setup

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/modfile"

	"github.com/fwilkerson/jig/internal/prose"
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

	// Both may be written at the same time, so each needs a buffer of its own.
	var printed, errPrinted bytes.Buffer

	p.out = io.MultiWriter(out, &printed)

	passes, env, testErr := p.test("", args, false, io.MultiWriter(stderr, &errPrinted))
	if passes {
		return testErr
	}

	mod, err := p.goMod()
	if err != nil {
		return err
	}

	if advice := testAdvice(printed.String()+errPrinted.String(), mod.Module.Path, os.Environ(), env); advice != "" {
		_, _ = fmt.Fprintf(stderr, "\n%s\n", advice)
	}

	return cmp.Or(testErr, ErrFound)
}

// testCheck runs all tests of the module.
var testCheck = check{"go test", project.testsAll}

// systemPath lists where a system and Homebrew keep their commands. It is the same wherever a test runs, unlike PATH.
const systemPath = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"

// test runs go test in dir, writes the captures of the tests that pass, and returns whether all pass, and the variables
// that the tests saw. With hidesPass, it prints nothing of a package that passes.
//
// go answers from an earlier run if that run had the same binary, and if each variable that the test read is as it was.
// -trimpath keeps the path of the checkout out of the binary, and testEnv keeps out what differs from one shell to the
// next. It also goes by the flags, so each run has -json, whose results hold what the tests reported.
func (p project) test(dir string, args []string, hidesPass bool, stderr io.Writer) (
	passes bool, env []string, err error,
) {
	goroot, env, err := p.testEnv()
	if err != nil {
		return false, nil, err
	}

	mod, err := os.ReadFile(p.path("go.mod"))
	if err != nil {
		return false, nil, err
	}

	var mu sync.Mutex

	p.out, stderr = lockedWriter{&mu, p.out}, lockedWriter{&mu, stderr}

	events := &testEvents{
		project: p, module: modfile.ModulePath(mod), args: readTestArgs(append(goFlags(env), args...)), hidesPass: hidesPass,
		stderr: stderr,
	}
	if hidesPass {
		events.args.json, events.args.showsPassed = false, false
	}

	flags := []string{"test", "-trimpath"}
	if !events.args.json { // whoever passes -json reads the events, and go then runs the tests as with -v
		flags = append(flags, "-json", fmt.Sprintf("-v=%t", events.args.verbose))
		args = withoutJSONOff(args)
	}

	env = append(env, prose.ReportVariable+"="+events.module)

	cmd := exec.Command(filepath.Join(goroot, "bin", "go"), append(flags, args...)...)
	cmd.Dir, cmd.Env, cmd.Stderr = dir, env, stderr
	cmd.WaitDelay = 5 * time.Second // a process that a test left behind may hold the output open

	p.out = events
	passes = p.runShown(cmd)
	events.end(passes)

	return passes, env, events.err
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

// testsAll tests each package of the module, and returns whether all pass. If not, advice says what to do about a
// failure that comes from how jig runs tests, and is empty where the output shows no sign of one. It prints what go
// test does of those that fail.
func (p project) testsAll() (passes bool, advice string) {
	mod, err := p.goMod()
	if err != nil {
		p.printf("%v\n", err)
		return false, ""
	}

	var printed bytes.Buffer

	run := p
	run.out = &printed

	passes, env, err := run.test(p.root, []string{"./..."}, true, &printed)
	p.printf("%s", printed.Bytes())

	// Even so, tests may have failed, which matters more.
	if err != nil {
		p.printf("%v\n", err)
	}

	if passes {
		return err == nil, ""
	}

	return false, testAdvice(printed.String(), mod.Module.Path, os.Environ(), env)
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

// testAdvice returns what to do about a failure that comes from how jig runs tests. It returns nothing where printed,
// the output of go test, shows no sign of that. The signs are:
//
//   - the name of a variable that is in shell, and not in seen, the variables of the tests
//   - a command that is not on PATH, which differs from that of the shell
//   - a missing file whose path starts with that of the module, as one from runtime.Caller does under -trimpath
func testAdvice(printed, module string, shell, seen []string) string {
	// With -json, or in a quoted string, a name can follow an escaped tab or newline.
	printed = strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(printed)

	// go sets PWD for each test, and a shell sets _ to the command that it runs.
	known := map[string]bool{"PWD": true, "_": true}

	for _, v := range seen {
		name, _, _ := strings.Cut(v, "=")
		known[name] = true
	}

	words := map[string]bool{}
	for _, word := range regexp.MustCompile(`\w+`).FindAllString(printed, -1) {
		words[word] = true
	}

	var hidden, advice []string

	for _, v := range shell {
		if name, _, _ := strings.Cut(v, "="); words[name] && !known[name] {
			hidden = append(hidden, name)
		}
	}

	if len(hidden) > 0 {
		slices.Sort(hidden)
		advice = append(advice, fmt.Sprintf("jig: tests do not see %s of your shell. Set what they need under "+
			"[env] in mise.toml.", strings.Join(hidden, ", ")))
	}

	if strings.Contains(printed, exec.ErrNotFound.Error()) {
		advice = append(advice, "jig: tests do not see the PATH of your shell. Name the command's tool under [tools] "+
			"in mise.toml, or its directory in _.path under [env].")
	}

	missing := regexp.MustCompile(`(?m)(^|[\s"'(])` + regexp.QuoteMeta(module) + `/[^\n:]*: no such file or directory`)
	if missing.MatchString(printed) {
		advice = append(advice, "jig: paths from runtime.Caller are not on disk. "+
			"Find files from the test's working directory.")
	}

	return strings.Join(advice, "\n")
}
