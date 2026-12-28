// Package release takes a project from main to a release that is out on GitHub, and that the project tried.
package release

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"

	"github.com/fwilkerson/jig/internal/setup"
)

// BuildTask is the mise task with which a project builds the files of a release. It gets the version and the path of an
// empty folder as its arguments. What it leaves in that folder goes on the release.
const BuildTask = "build-release"

// TryTask is the mise task with which a project tries a release. It gets the version as its argument, and fails if the
// release does not work.
const TryTask = "try-release"

// Run releases HEAD of main as version, with the notes in the file notesPath. The steps are: push main, wait for CI,
// run the task [BuildTask] in a clean checkout of a new annotated tag, push that tag, create the release on GitHub with
// the files that the task built, and run the task [TryTask]. A project may lack either task.
//
// Run keeps no state. It looks at what is on the remote and on GitHub, and does what is missing, so a second run goes
// on where one stopped. It checks all that it can before its first step.
//
// The error says in one line what stopped it, and what to do. What a command printed that failed goes to out.
func Run(ctx context.Context, version, notesPath string, out io.Writer, style setup.Style) error {
	r, err := prepare(ctx, version, notesPath)
	if err != nil {
		return err
	}

	r.out, r.style = out, style

	if !r.mainPushed {
		if err := r.step(ctx, "push main", r.pushMain); err != nil {
			return err
		}
	}

	said := []string{fmt.Sprintf("jig: %s is out", version)}

	if !r.tagPushed {
		wanted, err := r.workflows(ctx)
		if err != nil {
			return err
		}

		ran := false

		if len(wanted) > 0 {
			err = r.step(ctx, "CI", func(ctx context.Context) (_ string, err error) {
				ran, err = wanted.wait(ctx, r.runs)
				return "", err
			})
		}

		if err != nil {
			return err
		}

		if !ran {
			said = append(said, "There was no CI to wait for, since no workflow on GitHub runs for this commit")
		}
	}

	if r.hasBuild && r.url == "" {
		defer r.deleteBuild(ctx)

		if err := r.step(ctx, BuildTask, r.build); err != nil {
			return err
		}

		said[0] += fmt.Sprintf(" with %d file", len(r.files))
		if len(r.files) > 1 {
			said[0] += "s"
		}
	}

	if !r.tagPushed {
		if err := r.step(ctx, "push tag", r.pushTag); err != nil {
			return err
		}
	}

	if r.url == "" {
		if err := r.step(ctx, "GitHub release", r.publish); err != nil {
			return err
		}
	}

	if r.hasTry {
		if err := r.step(ctx, TryTask, r.try); err != nil {
			return err
		}

		said[0] += ", and " + TryTask + " passed"
	} else {
		said = append(said, "Nothing tried it, since the project has no mise task "+TryTask)
	}

	r.printf("%s. See %s\n", strings.Join(said, ". "), r.url)

	return nil
}

const (
	remote = "origin"
	branch = "main"

	again = "Then run the same command again"

	// grace is how long a command has to end after a SIGTERM, and how long what it leaves behind may hold its output.
	grace = 5 * time.Second

	// misread holds what means something else to gh in the path of a file.
	misread = "#*?["
)

// signature matches the line that starts the signature at the end of a tag.
var signature = regexp.MustCompile(`(?m)^-----BEGIN (PGP SIGNATURE|PGP MESSAGE|SIGNED MESSAGE|SSH SIGNATURE)-----$`)

// release is a release of a commit, with what of it exists already.
type release struct {
	root string
	// gitHubRepo is the repository that origin names, such as ada/shop, or empty if only gh can tell.
	gitHubRepo string
	version    string
	notes      string
	notesPath  string
	commit     string

	mainPushed bool
	tagged     bool // there is a tag in this clone
	tagIsNew   bool // this run created it
	tagPushed  bool
	url        string // of the release on GitHub, or empty if there is none
	hasBuild   bool   // the project has the task [BuildTask]
	hasTry     bool   // the project has the task [TryTask]

	buildDir string   // the temporary folder with the checkout and the built files, or "" if nothing was built
	files    []string // the paths of what goes on the release

	out   io.Writer
	style setup.Style
}

// build tags the commit, and builds the files of the release from the tag. If that fails, it deletes a tag that this
// run has created, so that the tag can go on a commit that fixes the cause.
func (r *release) build(ctx context.Context) (string, error) {
	if out, err := r.createTag(ctx); err != nil {
		return out, err
	}

	out, err := r.buildFiles(ctx)
	if err == nil {
		return "", nil
	}

	if r.tagPushed {
		return out, fmt.Errorf("%w. The tag %s is out, so no commit can change what it builds. If the cause is "+
			"outside of the project, put that right, and run the same command again. Otherwise fix it in the next "+
			"version",
			err, r.version)
	}

	if r.tagIsNew {
		// Someone may have ended the command, and the tag has to go all the same.
		_, _ = r.git(context.WithoutCancel(ctx), "tag", "-d", r.version)
	}

	return out, fmt.Errorf("%w. %s is not out, so put that right, with a commit if it takes one. %s",
		err, r.version, again)
}

// buildFiles runs [BuildTask] in a clean checkout of the tag, and sets files to what it built. It returns what the task
// printed.
func (r *release) buildFiles(ctx context.Context) (string, error) {
	// Go takes the version of a program from the tag in the clone, which another clone may have pushed.
	tag := "refs/tags/" + r.version
	if here, _ := r.git(ctx, "rev-parse", "--verify", tag+"^{commit}"); strings.TrimSpace(here) != r.commit {
		if _, err := r.git(ctx, "fetch", "--no-tags", remote, tag+":"+tag); err != nil {
			return "", fmt.Errorf("this clone lacks the tag, or has another one, which git tag -d %s deletes: %w",
				r.version, err)
		}
	}

	// git and mise know a folder by its path without links, and the usual one for temporary files is behind a link.
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return "", err
	}

	if strings.ContainsAny(temp, misread) {
		return "", fmt.Errorf("gh misreads the path of the folder for temporary files, %s. Set TMPDIR to one with "+
			"none of %s in it", temp, misread)
	}

	if r.buildDir, err = os.MkdirTemp(temp, "jig-release-"); err != nil {
		return "", err
	}

	folder := filepath.Join(r.buildDir, "files")
	if err := os.Mkdir(folder, 0o755); err != nil {
		return "", err
	}

	// mise run --at makes such a checkout too, but leaves it behind when the terminal closes or a SIGTERM reaches mise.
	// A hook may write files, for which Go would call the checkout dirty.
	if _, err := r.git(ctx, "-c", "core.hooksPath="+os.DevNull, "worktree", "add", "--quiet", "--detach",
		r.checkoutDir(), r.commit); err != nil {
		return "", err
	}

	cmd := r.command(ctx, "mise", "run", BuildTask, r.version, folder)
	cmd.Dir = r.checkoutDir()

	// mise may ask whether to trust the config in a new place. This one is of the commit that the developer releases.
	trusted := r.checkoutDir()
	if others := os.Getenv("MISE_TRUSTED_CONFIG_PATHS"); others != "" {
		trusted += string(filepath.ListSeparator) + others
	}

	cmd.Env = append(cmd.Environ(), "MISE_TRUSTED_CONFIG_PATHS="+trusted)

	out, err := combined(cmd)
	if err != nil {
		return out, fmt.Errorf("the task %s failed, as shown above", BuildTask)
	}

	r.files, err = filesToUpload(folder)

	return out, err
}

// checkVersion checks that the version fits the module path in go.mod, and is not below the last one on the remote.
// refs has the hash of each ref there, by its name.
func (r *release) checkVersion(refs map[string]string) error {
	mod, err := os.ReadFile(filepath.Join(r.root, "go.mod"))
	if err != nil {
		return err
	}

	path := modfile.ModulePath(mod)
	if _, major, _ := module.SplitPathVersion(path); !module.MatchPathMajor(r.version, major) {
		return fmt.Errorf("go.mod names the module %s, which cannot have the version %s. From v2 on, the path ends in "+
			"the major version, such as /v2", path, r.version)
	}

	last := ""

	for ref := range refs {
		if v, ok := strings.CutPrefix(ref, "refs/tags/"); ok && isVersion(v) && semver.Compare(v, last) > 0 {
			last = v
		}
	}

	if semver.Compare(r.version, last) < 0 {
		return fmt.Errorf("%s is not above %s, the last version. Choose a higher one", r.version, last)
	}

	return nil
}

// checkoutDir returns the folder of the clean checkout in which the build runs.
func (r *release) checkoutDir() string { return filepath.Join(r.buildDir, "checkout") }

// command returns a command that ends when ctx does, with all that it started. Of git and gh at a terminal, only the
// process itself ends, so a hook may go on.
func (r *release) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = r.root
	cmd.WaitDelay = grace
	// With this, no mise that runs here, also one that a task or a hook starts, puts its tasks in a group of their own.
	// So one signal to the group reaches them all.
	cmd.Env = append(cmd.Environ(), "MISE_TASK_PGID_MANAGED=1")

	if name != "mise" && hasTerminal() {
		// git and gh may ask for a passphrase there, so they stay in its session. The terminal sends a Ctrl-C to what
		// they started too, but a SIGTERM to jig ends only git or gh. What goes on can hold their output open for as
		// long as grace.
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.Cancel = func() error { return endGroup(cmd.Process.Pid) }
	}

	if name == "gh" && r.gitHubRepo != "" {
		cmd.Env = append(cmd.Environ(), "GH_REPO="+r.gitHubRepo) // it might pick another remote than origin
	}

	return cmd
}

// createTag tags the commit with the notes, unless the tag is there.
func (r *release) createTag(ctx context.Context) (string, error) {
	if r.tagged {
		return "", nil
	}

	// By itself, git takes out each line that starts with #, such as a Markdown heading. The config says whether it
	// signs the tag, for which -F has to be there without -a.
	cmd := r.command(ctx, "git", "tag", "--cleanup=verbatim", "-F", "-", r.version, r.commit)
	cmd.Stdin = strings.NewReader(r.notes)

	if out, err := cmd.CombinedOutput(); err != nil {
		return string(out), errors.New("git did not create the tag, as it says above. Put that right. " + again)
	}

	r.tagged, r.tagIsNew = true, true

	return "", nil
}

// deleteBuild deletes the folder of the build and its checkout, also after someone ended the command.
func (r *release) deleteBuild(ctx context.Context) {
	if r.buildDir == "" {
		return
	}

	// The build may leave a folder that is read-only, such as a module cache of Go.
	_ = filepath.WalkDir(r.buildDir, func(path string, entry fs.DirEntry, _ error) error {
		if entry != nil && entry.IsDir() {
			_ = os.Chmod(path, 0o700)
		}

		return nil
	})

	err := os.RemoveAll(r.buildDir)

	// Without the folder, this takes the checkout out of the list of git worktree. It fails if the checkout never got
	// there.
	_, _ = r.git(context.WithoutCancel(ctx), "worktree", "remove", "--force", "--force", r.checkoutDir())

	if err != nil {
		r.printf("jig: a folder of the build is left. Delete it yourself: %v\n", err)
	}
}

// findRelease looks for the release on GitHub, and sets url if it is there. It fails if the release is a draft or has
// other notes, or if gh cannot answer, as without a login.
func (r *release) findRelease(ctx context.Context) error {
	if _, err := exec.LookPath("gh"); err != nil {
		return errors.New("gh is not on PATH, and creates the release on GitHub. Install it, and run gh auth login")
	}

	// The list holds drafts too, and is empty where gh release view would fail.
	out, err := r.output(ctx, "gh", "api", "repos/{owner}/{repo}/releases?per_page=100")
	if err != nil {
		return fmt.Errorf("gh cannot read the releases on GitHub. See gh auth status. %w", err)
	}

	var releases []struct {
		Tag    string `json:"tag_name"`
		URL    string `json:"html_url"`
		APIURL string `json:"url"`
		Body   string `json:"body"`
		Draft  bool   `json:"draft"`
	}
	if err := json.Unmarshal([]byte(out), &releases); err != nil {
		return fmt.Errorf("gh api: %w", err)
	}

	for _, found := range releases {
		switch {
		case found.Tag != r.version:
			continue
		case found.Draft && r.hasBuild:
			// gh release delete goes by the tag. If a published release has the same one, it could delete that instead.
			return fmt.Errorf("GitHub has a draft of %s, which may lack files: %s. Delete it with gh api "+
				"--method DELETE %s, and run the same command again", r.version, found.URL, found.APIURL)
		case found.Draft:
			return fmt.Errorf("GitHub has a draft of %s. Publish or delete it first: %s", r.version, found.URL)
		case !sameNotes(found.Body, r.notes):
			return fmt.Errorf("the release %s on GitHub has other notes than %s. If the file is right, run "+
				"gh release edit %s --notes-file %s", r.version, r.notesPath, r.version, r.notesPath)
		}

		r.url = found.URL
	}

	return nil
}

// findTag looks for the tag of the version, here and on the remote, and sets tagged and tagPushed. It fails if the tag
// is on another commit or holds other notes. refs has the hash of each ref on the remote, by its name.
func (r *release) findTag(ctx context.Context, refs map[string]string) error {
	name := "refs/tags/" + r.version

	tag, pushed := refs[name]
	if pushed {
		// The clone may lack a tag that another one pushed.
		if _, err := r.git(ctx, "fetch", "--quiet", "--no-tags", remote, name); err != nil {
			return err
		}
	} else {
		here, err := r.git(ctx, "for-each-ref", "--format=%(objectname)", name)
		if err != nil || here == "" {
			return err
		}

		tag = strings.TrimSpace(here)
	}

	commit, err := r.git(ctx, "rev-parse", tag+"^{commit}")
	if err != nil {
		return err
	}

	commit = strings.TrimSpace(commit)

	// For a tag without a message, this shows the commit, whose message is not the notes either.
	object, err := r.git(ctx, "cat-file", "-p", tag)
	if err != nil {
		return err
	}

	_, message, _ := strings.Cut(object, "\n\n")
	if at := signature.FindStringIndex(message); at != nil {
		message = message[:at[0]]
	}

	advice := fmt.Sprintf("It stays there, so choose the next version for what came since. If GitHub has no release "+
		"%s yet, run gh release create %[1]s --verify-tag --notes-file %s", r.version, r.notesPath)
	if r.hasBuild {
		advice += " <files>, with the files that " + BuildTask + " builds in a checkout of the tag"
	}

	if !pushed {
		advice = fmt.Sprintf("It was never pushed. If nobody needs it, run git tag -d %s, and this command again",
			r.version)
	}

	switch {
	case commit != r.commit:
		return fmt.Errorf("the tag %s is on commit %.7s, and not on %.7s, the last one of %s. %s",
			r.version, commit, r.commit, branch, advice)
	case !sameNotes(message, r.notes):
		if pushed {
			advice = fmt.Sprintf("It stays as it is, so put its notes in the file. git show %s has them", r.version)
		}

		return fmt.Errorf("the tag %s does not hold the notes in %s. %s", r.version, r.notesPath, advice)
	}

	r.tagged, r.tagPushed = true, pushed

	return nil
}

func (r *release) git(ctx context.Context, args ...string) (string, error) {
	return r.output(ctx, "git", args...)
}

func (r *release) output(ctx context.Context, name string, args ...string) (string, error) {
	return output(r.command(ctx, name, args...))
}

func (r *release) printf(format string, args ...any) { _, _ = fmt.Fprintf(r.out, format, args...) }

// publish creates the release on GitHub, for the tag that is there. gh shows it to nobody until it has all files.
func (r *release) publish(ctx context.Context) (string, error) {
	args := []string{"release", "create", r.version, "--verify-tag", "--title", r.version, "--notes-file", "-"}

	cmd := r.command(ctx, "gh", append(args, r.files...)...)
	cmd.Stdin = strings.NewReader(r.notes)

	out, err := output(cmd)
	if err != nil {
		return "", fmt.Errorf("the tag %s is out, but not its release: %w. Put that right. %s", r.version, err, again)
	}

	r.url = strings.TrimSpace(out)

	return "", nil
}

func (r *release) pushMain(ctx context.Context) (string, error) {
	// The tag has to wait for CI, whatever push.followTags says.
	out, err := combined(r.command(ctx, "git", "push", "--no-follow-tags", remote, "refs/heads/"+branch))
	if err != nil {
		return out, errors.New("git did not push main, as it says above. Put that right. " + again)
	}

	return "", nil
}

// pushTag tags the commit, and pushes the tag. If the push fails, it deletes a tag that this run has created, so that
// the tag can go on a commit that fixes the cause.
func (r *release) pushTag(ctx context.Context) (string, error) {
	if out, err := r.createTag(ctx); err != nil {
		return out, err
	}

	out, err := combined(r.command(ctx, "git", "push", "--no-follow-tags", remote, "refs/tags/"+r.version))
	if err == nil {
		return "", nil
	}

	if r.tagIsNew {
		// Someone may have ended the command, and the tag has to go all the same.
		ctx := context.WithoutCancel(ctx)
		// The tag may be out if just the answer of the remote got lost. Where this cannot tell, the tag stays.
		if found, err := r.git(ctx, "ls-remote", remote, "refs/tags/"+r.version); err == nil && found == "" {
			_, _ = r.git(ctx, "tag", "-d", r.version)
		}
	}

	return out, fmt.Errorf("the tag %s is not out, for the reason above. Put that right, with a commit if it takes "+
		"one. %s", r.version, again)
}

// runs returns the runs of CI that the push of the commit to main started, the newest first.
func (r *release) runs(ctx context.Context) ([]run, error) {
	query := url.Values{"head_sha": {r.commit}, "branch": {branch}, "event": {"push"}, "per_page": {"100"}}

	out, err := r.output(ctx, "gh", "api", "repos/{owner}/{repo}/actions/runs?"+query.Encode())
	if err != nil {
		return nil, err
	}

	var found struct {
		Runs []run `json:"workflow_runs"`
	}

	return found.Runs, json.Unmarshal([]byte(out), &found)
}

// step does one step of the release, and shows a person how it went. do returns what to show if it fails, and an error
// that says what to do before the next run.
func (r *release) step(ctx context.Context, name string, do func(context.Context) (string, error)) error {
	start := time.Now()
	printed, err := do(ctx)

	if r.style.Person {
		r.printf("%s", r.style.StatusLine(name, err == nil, time.Since(start), len("GitHub release")))
	}

	if err == nil {
		return nil
	}

	if ctx.Err() != nil {
		return fmt.Errorf("stopped at %s: someone ended the command. To go on, run it again", name)
	}

	printed = strings.TrimSpace(printed)
	if printed != "" && r.style.Person {
		r.printf("%s\n", r.style.Problems(name, printed+"\n"))
	} else if printed != "" {
		r.printf("%s\n", printed)
	}

	return fmt.Errorf("stopped at %s: %w", name, err)
}

func (r *release) try(ctx context.Context) (string, error) {
	out, err := combined(r.command(ctx, "mise", "run", TryTask, r.version))
	if err != nil {
		return out, fmt.Errorf("%s is out at %s, and does not work, as shown above. It needs a next version "+
			"with a fix. If only the try was at fault, run the same command again, or after a commit, mise run %s %s",
			r.version, r.url, TryTask, r.version)
	}

	return "", nil
}

// workflows returns the workflows that a push of the commit to main starts.
func (r *release) workflows(ctx context.Context) (workflows, error) {
	const dir = ".github/workflows/"

	names, err := r.git(ctx, "ls-tree", "--name-only", "-z", r.commit, dir)
	if err != nil {
		return nil, err
	}

	wanted := workflows{}

	for name := range strings.SplitSeq(names, "\x00") {
		if ext := filepath.Ext(name); ext != ".yml" && ext != ".yaml" {
			continue
		}

		text, err := r.git(ctx, "show", r.commit+":"+name)
		if err != nil {
			return nil, err
		}

		if starts := startsOnPush(text); starts != never {
			wanted[name] = starts
		}
	}

	return wanted, nil
}

// combined runs cmd, and returns all that it prints.
func combined(cmd *exec.Cmd) (string, error) {
	out, err := cmd.CombinedOutput()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // the command passed, and left a process behind that holds its output open
	}

	return string(out), err
}

// endGroup ends each process in the group of leader, and returns once none is left. It kills those that go on for
// longer than [grace].
func endGroup(leader int) error {
	if errors.Is(syscall.Kill(-leader, syscall.SIGTERM), syscall.ESRCH) {
		return os.ErrProcessDone
	}

	for end := time.Now().Add(grace); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if errors.Is(syscall.Kill(-leader, 0), syscall.ESRCH) {
			return nil
		}
	}

	return syscall.Kill(-leader, syscall.SIGKILL)
}

// filesToUpload returns the path of each file in the folder that [BuildTask] filled. It fails on what gh or GitHub
// would refuse only once the tag is out.
func filesToUpload(folder string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}

	if len(entries) == 0 {
		return nil, fmt.Errorf("the task %s left no file in the folder that it gets as its second argument", BuildTask)
	}

	var files []string

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}

		why := ""

		switch {
		case info.IsDir():
			why = "is a folder. A release takes only files, such as an archive of it"
		case !info.Mode().IsRegular():
			why = "is a link or no file at all. A release takes only files"
		case info.Size() == 0:
			why = "is empty. GitHub takes no empty file"
		case strings.ContainsAny(info.Name(), misread+`\`):
			why = "has a name that gh misreads. Use none of " + misread + `\ in it`
		}

		if why != "" {
			return nil, fmt.Errorf("the task %s left %s, which %s", BuildTask, info.Name(), why)
		}

		files = append(files, filepath.Join(folder, info.Name()))
	}

	return files, nil
}

// gitHubRepo returns the owner and name of the repository on github.com that the URL of a remote names. It returns
// nothing for another host, which may be an alias in the config of ssh that only gh can resolve.
func gitHubRepo(remoteURL string) string {
	at := regexp.MustCompile(`^(?:\w+://)?(?:[^@/]+@)?(?:ssh\.)?github\.com(?::\d+/|[:/])/*([^/]+/[^/]+?)(?:\.git)?/*$`)
	if m := at.FindStringSubmatch(remoteURL); m != nil {
		return m[1]
	}

	return ""
}

// hasTerminal reports whether jig runs at a terminal, where a command can ask the developer something.
func hasTerminal() bool {
	terminal, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}

	_ = terminal.Close()

	return true
}

// isVersion reports whether v is written as vX.Y.Z.
func isVersion(v string) bool {
	return semver.IsValid(v) && semver.Canonical(v) == v && semver.Prerelease(v) == ""
}

// output runs cmd, and returns what it prints to stdout. The error holds in one line what it prints to stderr.
func output(cmd *exec.Cmd) (string, error) {
	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", strings.Join(cmd.Args[:2], " "), err,
			strings.TrimSuffix(strings.Join(strings.Fields(stderr.String()), " "), "."))
	}

	return string(out), nil
}

// prepare checks that HEAD can be released as version, and finds what of the release exists. It changes nothing.
func prepare(ctx context.Context, version, notesPath string) (*release, error) {
	if !isVersion(version) {
		return nil, fmt.Errorf("%q is no version for a release. Write it as in v1.2.3", version)
	}

	notes, err := os.ReadFile(notesPath)
	if err != nil {
		return nil, fmt.Errorf("there are no notes: %w. Write in that file what the release changes", err)
	}

	r := &release{version: version, notes: strings.TrimSpace(string(notes)) + "\n", notesPath: notesPath}
	if r.notes == "\n" {
		return nil, fmt.Errorf("%s is empty. Write in it what the release changes", notesPath)
	}

	top, err := r.git(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}

	r.root = strings.TrimSpace(top)

	origin, err := r.git(ctx, "remote", "get-url", remote)
	if err != nil {
		return nil, err
	}

	r.gitHubRepo = gitHubRepo(strings.TrimSpace(origin))

	current, err := r.git(ctx, "branch", "--show-current")
	if err != nil {
		return nil, err
	}

	if current = strings.TrimSpace(current); current != branch {
		return nil, fmt.Errorf("a release comes from %s, and this is %s. Run git switch %s",
			branch, cmp.Or(current, "no branch"), branch)
	}

	changed, err := r.git(ctx, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return nil, err
	}

	if changed != "" {
		return nil, fmt.Errorf("these changes are not committed: %s. Commit them, or take them back",
			strings.Join(strings.Fields(changed), " "))
	}

	commit, err := r.git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}

	r.commit = strings.TrimSpace(commit)

	list, err := r.git(ctx, "ls-remote", remote)
	if err != nil {
		return nil, err
	}

	refs := map[string]string{}

	for line := range strings.Lines(list) {
		if hash, name, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			refs[name] = hash
		}
	}

	if pushed := refs["refs/heads/"+branch]; pushed != "" {
		r.mainPushed = pushed == r.commit

		// git also fails here on a commit that this clone does not have.
		if _, err := r.git(ctx, "merge-base", "--is-ancestor", pushed, r.commit); err != nil {
			return nil, fmt.Errorf("%s lacks commits that %s has. Run git pull --rebase, and look at what came",
				branch, remote)
		}
	}

	if err := r.checkVersion(refs); err != nil {
		return nil, err
	}

	var tasks []struct {
		Name string `json:"name"`
	}

	out, err := r.output(ctx, "mise", "tasks", "ls", "--hidden", "--json")
	if err == nil {
		err = json.Unmarshal([]byte(out), &tasks)
	}

	if err != nil {
		return nil, err
	}

	for _, task := range tasks {
		r.hasBuild = r.hasBuild || task.Name == BuildTask
		r.hasTry = r.hasTry || task.Name == TryTask
	}

	if err := r.findTag(ctx, refs); err != nil {
		return nil, err
	}

	return r, r.findRelease(ctx)
}

// sameNotes compares notes without their line ends, which a web page may change, and the space around them.
func sameNotes(a, b string) bool {
	plain := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	return plain(a) == plain(b)
}
