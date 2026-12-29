// Package setup gives a Go repository the config that jig shares, and runs the tools that the config is for. [Init]
// writes it, [Check] and [Fix] run the tools on the repository, and [Hook] runs them on a commit.
//
// jig owns each file in .config/jig, .config/mise/conf.d/jig.toml, and the skill legible for Claude Code. Init writes
// them again after an upgrade, but leaves alone a skill legible that jig did not write. What a project adds goes in
// files that Init never changes: mise.toml, lefthook.yml, .rumdl.toml and .golangci.yml.
// Init also has GoLand use jig's linters, where a project is open in it.
package setup

import (
	"bytes"
	"embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Init writes what jig shares to the repository that the working directory is in, and prints what it wrote and what is
// left to do. version is the version of jig that go.mod should require. If it is empty, go.mod keeps the one it has, or
// gets the one that go get picks. jigMise is the content of jig's own mise.toml, which
// sets the versions of the tools.
func Init(version, jigMise string, out io.Writer) error {
	p, err := open(out)
	if err != nil {
		return err
	}

	p.jigMise = jigMise

	top, err := p.output("git", "rev-parse", "--show-cdup")
	if err != nil {
		return fmt.Errorf("%w\njig commits to git. Run git init first", err)
	}

	if strings.TrimSpace(top) != "" {
		return fmt.Errorf("%s holds the go.mod, but it is not the root of its git repository. "+
			"jig sets up only a repository whose root is a Go module", p.root)
	}

	if _, err := exec.LookPath("mise"); err != nil {
		return errNoMise
	}

	generated := []string{"go.mod", "go.sum", ".config/mise/mise.lock", "mise.lock", vendored}

	before := p.read(generated)
	if err := p.requireJig(version); err != nil {
		return err
	}

	wrote, skillTodo, err := p.writeConfig()
	if err != nil {
		return err
	}

	wroteGoLand, golandTodo := p.setUpGoLand()
	wrote = append(wrote, wroteGoLand...)

	if err := p.lockTools(); err != nil {
		return err
	}

	after := p.read(generated)
	for _, name := range generated {
		if before[name] != after[name] {
			wrote = append(wrote, name)
		}
	}

	slices.Sort(wrote)

	for _, name := range wrote {
		p.printf("wrote %s\n", name)
	}

	if own := p.ownLegible(); own != "" {
		p.printf("left your own %s alone. To have jig's, delete that file, and run go tool jig init again.\n", own)
	}

	installed, left, err := p.installHook()
	if err != nil {
		return err
	}

	if installed {
		p.printf("installed the git hook, which fixes and checks the files of each commit in this clone\n")
	}

	if !installed && len(wrote) == 0 && len(skillTodo) == 0 {
		p.printf("Nothing to write: this repository has what this version of jig shares.\n")
	}

	check, tasks, err := p.taskTodo()
	if err != nil {
		return err
	}

	versions, err := p.versionTodo()
	if err != nil {
		return err
	}

	if config := p.find(rumdlNames); !p.mentions(config, rumdlConfig) {
		left = append(left, fmt.Sprintf("jig checks Markdown by its own rules alone, and not by %s. To have both, put "+
			"this in .rumdl.toml, above what you keep of yours: extends = %q", config, rumdlConfig))
	}

	if p.mentions(legibleSkill, owned) && p.ignores(legibleSkill) {
		left = append(left, fmt.Sprintf("git ignores %s, so other clones lack it, and jig check may fail there. "+
			"Run git add --force %[1]s to commit it all the same.", legibleSkill))
	}

	if left = slices.Concat(left, skillTodo, tasks, versions, golandTodo); len(left) > 0 {
		p.printf("\nLeft for you to do:\n")
	}

	for _, l := range left {
		p.printf("- %s\n", l)
	}

	p.printf("\nNext, run: %s\n", check)

	return nil
}

const (
	jigModule = "github.com/fwilkerson/jig"

	golangciConfig = ".config/jig/golangci.yml"
	lefthookConfig = ".config/jig/lefthook.yml"
	miseConfig     = ".config/mise/conf.d/jig.toml"
	rumdlConfig    = ".config/jig/rumdl.toml"

	// legibleSkill is where Claude Code finds /legible.
	legibleSkill = ".claude/skills/legible/SKILL.md"

	// vendored lists the modules in a vendor directory, which go refuses if go.mod says otherwise.
	vendored = "vendor/modules.txt"

	// owned is in the first line of each file that jig owns. In a skill, that is the first line of its front matter.
	owned = "jig init writes this file"
)

//go:embed files
var files embed.FS

var errNoMise = errors.New("mise is not on PATH, and it installs the tools that jig runs. " +
	"Install it from https://mise.jdx.dev, then run this again")

// The names under which each tool finds a project's own config.
var (
	golangciNames = []string{".golangci.yml", ".golangci.yaml", ".golangci.toml", ".golangci.json"}
	lefthookNames = []string{
		"lefthook.yml", "lefthook.yaml", "lefthook.toml", "lefthook.json", "lefthook.jsonc",
		".lefthook.yml", ".lefthook.yaml", ".lefthook.toml", ".lefthook.json", ".lefthook.jsonc",
		".config/lefthook.yml", ".config/lefthook.yaml", ".config/lefthook.toml", ".config/lefthook.json",
		".config/lefthook.jsonc",
	}
	rumdlNames = []string{
		".rumdl.toml", "rumdl.toml", ".config/rumdl.toml",
		".markdownlint.json", ".markdownlint.jsonc", ".markdownlint.yaml", ".markdownlint.yml",
	}
)

var (
	// lefthookSetting matches a setting of how lefthook prints. In YAML, a line of a script is indented, and so not
	// taken for one. JSON has its keys in quotes.
	lefthookSetting = regexp.MustCompile(`(?m)^(output|colors)\s*[:=]|"(output|colors)"\s*:`)

	configFile = regexp.MustCompile(`[^\s"',\[\]]+\.(?:ya?ml|toml|jsonc?)\b`)
)

// toolPin matches the name and version of a tool in the config that jig writes for mise, and in jig's own mise.toml. It
// leaves out go, whose version comes from go.mod.
var toolPin = regexp.MustCompile(`(?m)^(golangci-lint|lefthook|rumdl) = "([^"]+)"`)

type goMod struct {
	Module struct{ Path string }
	Go     string
	Tool   []struct{ Path string }
}

// A project is a repository whose root holds a go.mod.
type project struct {
	root string
	out  io.Writer

	// jigMise is the content of jig's own mise.toml, and not of the project's. Only Init and Check set it, since no
	// other command calls config.
	jigMise string
}

func (p project) command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = p.root

	return cmd
}

// config returns the content of each file that jig owns. That leaves out the skill where the project has its own.
func (p project) config() (map[string]string, error) {
	replacer, err := p.versionReplacer()
	if err != nil {
		return nil, err
	}

	config := map[string]string{}

	sources := map[string]string{
		golangciConfig: "golangci.yml", lefthookConfig: "lefthook.yml", miseConfig: "mise.toml",
		rumdlConfig: "rumdl.toml",
	}
	if p.ownLegible() == "" {
		sources[legibleSkill] = "legible.md"
	}

	for path, source := range sources {
		text, err := files.ReadFile("files/" + source)
		if err != nil {
			return nil, err
		}

		config[path] = replacer.Replace(string(text))
	}

	for _, name := range p.lefthookSettings() {
		config[lefthookConfig] = strings.Replace(config[lefthookConfig], "\n"+name+": false\n", "\n", 1)
	}

	return config, nil
}

// find returns the first of names that the project has, or an empty string.
func (p project) find(names []string) string {
	i := slices.IndexFunc(names, func(name string) bool {
		_, err := os.Stat(p.path(name))
		return err == nil
	})
	if i < 0 {
		return ""
	}

	return names[i]
}

// fromRoot returns a full path as it is from the root, or unchanged for a file elsewhere.
func (p project) fromRoot(path string) string {
	// mise follows links to a file, and the root may be the path of a link.
	root, err := filepath.EvalSymlinks(p.root)
	if err != nil {
		root = p.root
	}

	for _, root := range []string{p.root, root} {
		if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
			return rel
		}
	}

	return path
}

func (p project) goMod() (goMod, error) {
	var mod goMod

	out, err := p.output("go", "mod", "edit", "-json")
	if err != nil {
		return mod, err
	}

	return mod, json.Unmarshal([]byte(out), &mod)
}

// ignores reports whether git, run with options, ignores the file at path. It ignores none that is staged or committed.
func (p project) ignores(path string, options ...string) bool {
	_, err := p.output("git", append(options, "check-ignore", "--quiet", "--", path)...)
	return err == nil
}

// installHook has git run lefthook on each commit in this clone, unless that would stop a hook of the project's own.
func (p project) installHook() (installed bool, todo []string, err error) {
	const again = "then run go tool jig init again"

	config := p.find(lefthookNames)
	if !p.mentions(config, lefthookConfig) {
		// Before the config names jig's, the hook would not run jig.
		todo = append(todo, fmt.Sprintf("%s does not run jig on a commit. Add %s to its list extends, %s.",
			config, lefthookConfig, again))
	}

	// git config exits 1 if the setting is not there.
	if dir, err := p.output("git", "config", "core.hooksPath"); err == nil {
		return false, append(todo, fmt.Sprintf("git runs the hooks in %s, as core.hooksPath says, and so not jig's. "+
			"Have its pre-commit hook run mise exec -- lefthook run pre-commit. Or move what it does to %s, "+
			"unset core.hooksPath, %s.", strings.TrimSpace(dir), config, again)), nil
	}

	dir, err := p.output("git", "rev-parse", "--git-path", "hooks")
	if err != nil {
		return false, nil, err
	}

	dir = strings.TrimSpace(dir)
	isInstalled := false

	dump, err := p.output("mise", "exec", "--", "lefthook", "dump", "--format", "json")
	if err != nil {
		return false, nil, err
	}

	// Its keys are the hooks, and a few settings.
	merged := map[string]any{"pre-commit": nil}
	if err := json.Unmarshal([]byte(dump), &merged); err != nil {
		return false, nil, fmt.Errorf("lefthook dump: %w", err)
	}

	hooks, _ := os.ReadDir(p.path(dir)) // git needs no such directory
	for _, h := range hooks {
		path := filepath.Join(dir, h.Name())
		if p.mentions(path, "lefthook") {
			isInstalled = isInstalled || h.Name() == "pre-commit"
			continue
		}

		// lefthook would rename a hook of the project's own that its config names too, and git would run it no more.
		if _, takes := merged[h.Name()]; takes {
			todo = append(todo, fmt.Sprintf("git runs your own hook %s, and lefthook would take its place. So jig's "+
				"does not run on a commit yet. Add what yours does to %s as a "+
				"job, delete it, %s.", path, config, again))
		}
	}

	if isInstalled || len(todo) > 0 {
		return false, todo, nil
	}

	_, err = p.output("mise", "exec", "--", "lefthook", "install")

	return err == nil, nil, err
}

// lefthookSettings returns the settings of how lefthook prints that the project makes, in its config or in a file that
// this names. In lefthook, a file overrides the one that extends it, so jig's has to leave these out.
func (p project) lefthookSettings() []string {
	config := p.find(lefthookNames)
	files := []string{config}

	for _, name := range configFile.FindAllString(p.read(files)[config], -1) {
		if name != lefthookConfig {
			files = append(files, name)
		}
	}

	var names []string

	for _, text := range p.read(files) {
		for _, set := range lefthookSetting.FindAllStringSubmatch(text, -1) {
			names = append(names, set[1]+set[2])
		}
	}

	return names
}

// lockTools has mise write the checksum of each tool that jig runs. mise would do so on the first check otherwise.
func (p project) lockTools() error {
	tools := []string{
		"--platform", "linux-x64,macos-arm64,macos-x64", "go", "golangci-lint", "lefthook", "rumdl",
	}
	if _, err := p.output("mise", append([]string{"lock", "--check"}, tools...)...); err == nil {
		return nil
	}

	_, err := p.output("mise", append([]string{"lock"}, tools...)...)

	return err
}

// mentions reports whether the file at path holds text.
func (p project) mentions(path, text string) bool {
	return path != "" && strings.Contains(p.read([]string{path})[path], text)
}

// output runs a command and returns what it prints to stdout. The error holds what the command prints to stderr.
func (p project) output(name string, args ...string) (string, error) {
	return output(p.command(name, args...))
}

// ownLegible returns the path of the project's own /legible, or an empty string if it has none.
func (p project) ownLegible() string {
	// jig's skill would hide a command of the same name.
	path := p.find([]string{legibleSkill, ".claude/commands/legible.md"})
	if path == "" || writtenByJig(p.read([]string{path})[path]) {
		return ""
	}

	return path
}

// path returns the path of a file that name gives from the root. name may also be a full path, as git gives for a hook
// in a worktree.
func (p project) path(name string) string {
	if filepath.IsAbs(name) {
		return name
	}

	return filepath.Join(p.root, name)
}

func (p project) printf(format string, args ...any) { _, _ = fmt.Fprintf(p.out, format, args...) }

// read returns the content of each file that is there.
func (p project) read(names []string) map[string]string {
	content := map[string]string{}

	for _, name := range names {
		if body, err := os.ReadFile(p.path(name)); err == nil {
			content[name] = string(body)
		}
	}

	return content
}

// requireJig makes jig a tool in go.mod, at version, and tidies go.mod as jig check asks. Without a version, it leaves
// a jig that is there as it is.
func (p project) requireJig(version string) error {
	mod, err := p.goMod()
	if err != nil {
		return err
	}

	query := jigModule
	if version != "" {
		query += "@" + version
	}

	isTool := slices.ContainsFunc(mod.Tool, func(t struct{ Path string }) bool { return t.Path == jigModule })

	// A version comes from go run with that version. The project has to run what writes its config, so go.mod takes it.
	switch {
	case isTool && version == "":
	case mod.Module.Path == jigModule:
		_, err = p.output("go", "mod", "edit", "-tool="+jigModule)
	default:
		_, err = p.output("go", "get", "-tool", query)
	}

	if err != nil {
		return err
	}

	return p.tidy()
}

// stale returns each file of jig's that is not as this version of jig writes it.
func (p project) stale() ([]string, error) {
	config, err := p.config()
	if err != nil {
		return nil, err
	}

	var stale []string

	for path, text := range config {
		if p.read([]string{path})[path] != text {
			stale = append(stale, path)
		}
	}

	slices.Sort(stale)

	return stale, nil
}

// taskTodo says what to do about each mise task of the project that hides one of jig's. It also returns the command
// that runs jig's check, which is not mise run check if that task is hidden.
func (p project) taskTodo() (check string, todo []string, err error) {
	out, err := p.output("mise", "tasks", "ls", "--hidden", "--json")
	if err != nil {
		return "", nil, err
	}

	var tasks []struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	}
	if err := json.Unmarshal([]byte(out), &tasks); err != nil {
		return "", nil, fmt.Errorf("mise tasks ls --json: %w", err)
	}

	check = "mise run check"

	for _, t := range tasks {
		if t.Name != "check" && t.Name != "fix" || strings.HasSuffix(filepath.ToSlash(t.Source), "/"+miseConfig) {
			continue
		}

		todo = append(todo, fmt.Sprintf("%s has a task named %s, which hides jig's. Rename it, or go on running jig's "+
			"with go tool jig %s.", p.fromRoot(t.Source), t.Name, t.Name))

		if t.Name == "check" {
			check = "go tool jig check"
		}
	}

	return check, todo, nil
}

// tidy does what go mod tidy -diff in Check asks for. go get leaves go.sum without what the tests of jig need, and with
// the sums of an older jig.
func (p project) tidy() error {
	// With -e, code that does not build stops nothing here.
	if _, err := p.output("go", "mod", "tidy", "-e"); err != nil {
		return err
	}

	if p.find([]string{vendored}) == "" {
		return nil
	}

	_, err := p.output("go", "mod", "vendor", "-e")

	return err
}

// versionReplacer returns a replacer that puts the versions into a file that jig embeds, where a placeholder such as
// RUMDL_VERSION stands for each. The version of Go comes from go.mod, and those of the tools from jigMise.
func (p project) versionReplacer() (*strings.Replacer, error) {
	mod, err := p.goMod()
	if err != nil {
		return nil, err
	}

	byTool := map[string]string{}
	for _, pin := range toolPin.FindAllStringSubmatch(p.jigMise, -1) {
		byTool[pin[1]] = pin[2]
	}

	replace := []string{"GO_VERSION", mod.Go}

	for _, t := range []struct{ tool, placeholder string }{
		{"golangci-lint", "GOLANGCI_LINT_VERSION"}, {"lefthook", "LEFTHOOK_VERSION"}, {"rumdl", "RUMDL_VERSION"},
	} {
		if byTool[t.tool] == "" {
			return nil, fmt.Errorf("mise.toml at the root of jig sets no version of %s. Add it under [tools], as in "+
				"%[1]s = \"1.2.3\"", t.tool)
		}

		replace = append(replace, t.placeholder, byTool[t.tool])
	}

	return strings.NewReplacer(replace...), nil
}

// versionTodo says what to do about each tool that the project's own config takes at another version than jig's.
func (p project) versionTodo() ([]string, error) {
	out, err := p.output("mise", "ls", "--current", "--json")
	if err != nil {
		return nil, err
	}

	var tools map[string][]struct {
		Version string `json:"version"`
		Source  struct {
			Path string `json:"path"`
		} `json:"source"`
	}
	if err := json.Unmarshal([]byte(out), &tools); err != nil {
		return nil, fmt.Errorf("mise ls --current --json: %w", err)
	}

	var todo []string

	for _, pin := range toolPin.FindAllStringSubmatch(p.read([]string{miseConfig})[miseConfig], -1) {
		name, version := pin[1], pin[2]
		for _, t := range tools[name] {
			if t.Version != version {
				todo = append(todo, fmt.Sprintf("%s has %s %s, and jig's config is for %s. Take it out there, or some "+
					"checks may fail.", p.fromRoot(t.Source.Path), name, t.Version, version))
			}
		}
	}

	return todo, nil
}

// writeConfig writes each file of jig's that is missing or out of date, and returns the paths it wrote. It also starts
// a lefthook.yml and a .rumdl.toml for the project's own settings, unless the project has such a config under any name.
// It fails rather than overwrite a file that jig did not write. todo says what to do where it cannot write the skill.
func (p project) writeConfig() (wrote, todo []string, err error) {
	config, err := p.config()
	if err != nil {
		return nil, nil, err
	}

	stale, err := p.stale()
	if err != nil {
		return nil, nil, err
	}

	for path, text := range p.read(stale) {
		if !writtenByJig(text) {
			return nil, nil, fmt.Errorf("jig did not write %s, and needs that path for its own config. Move your file",
				path)
		}
	}

	for _, own := range []struct {
		names  []string
		source string
	}{{lefthookNames, "lefthook.yml"}, {rumdlNames, "rumdl.toml"}} {
		if p.find(own.names) != "" {
			continue
		}

		text, err := files.ReadFile("files/project/" + own.source)
		if err != nil {
			return nil, nil, err
		}

		config[own.names[0]] = string(text)
		stale = append(stale, own.names[0])
	}

	for _, path := range stale {
		err := os.MkdirAll(filepath.Dir(p.path(path)), 0o755)
		if err == nil {
			err = os.WriteFile(p.path(path), []byte(config[path]), 0o644)
		}

		switch {
		case err == nil:
			wrote = append(wrote, path)
		case path == legibleSkill: // a sandbox for agents may keep them from changing a skill
			todo = append(todo, fmt.Sprintf("jig could not write its skill: %v. Run go tool jig init again where "+
				"it can.", err))
		default:
			return nil, nil, err
		}
	}

	return wrote, todo, nil
}

// open finds the project of the working directory.
func open(out io.Writer) (project, error) {
	p := project{root: ".", out: out}

	mod, err := p.output("go", "env", "GOMOD")
	if err != nil {
		return p, err
	}

	mod = strings.TrimSpace(mod)
	if mod == "" || mod == os.DevNull {
		return p, errors.New("there is no go.mod here. Run go mod init first")
	}

	p.root = filepath.Dir(mod)

	return p, nil
}

// openForTools is open for a command that runs tools from mise. It fails if mise is not installed.
func openForTools(out io.Writer) (project, error) {
	if _, err := exec.LookPath("mise"); err != nil {
		return project{}, errNoMise // which each tool would say in its own words
	}

	return open(out)
}

// output runs cmd and returns what it prints to stdout. The error holds what cmd prints to stderr.
func output(cmd *exec.Cmd) (string, error) {
	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w\n%s", strings.Join(cmd.Args, " "), err, bytes.TrimSpace(stderr.Bytes()))
	}

	return string(out), nil
}

// writtenByJig reports whether text is that of a file that jig owns.
func writtenByJig(text string) bool {
	first, _, _ := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n")
	return strings.Contains(first, owned)
}
