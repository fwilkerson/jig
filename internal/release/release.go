// Package release takes a project from main to a release that is out on GitHub, and that the project tried.
package release

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"

	"github.com/fwilkerson/jig/internal/setup"
)

// TryTask is the mise task with which a project tries a release. It gets the version as its argument, and fails if the
// release does not work.
const TryTask = "try-release"

// Run releases HEAD of main as version, with the notes in the file notesPath. The steps are: push main, wait for CI,
// push an annotated tag, create the release on GitHub, and run the task [TryTask].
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
	tagPushed  bool
	url        string // of the release on GitHub, or empty if there is none
	hasTry     bool

	out   io.Writer
	style setup.Style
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

// combined runs a command in the root, and returns all that it prints.
func (r *release) combined(ctx context.Context, name string, args ...string) (string, error) {
	out, err := r.command(ctx, name, args...).CombinedOutput()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // the command passed, and left a process behind that holds its output open
	}

	return string(out), err
}

func (r *release) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = r.root
	// A command may have started others, as git does with a hook, and has to end them.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second

	if name == "gh" && r.gitHubRepo != "" {
		cmd.Env = append(cmd.Environ(), "GH_REPO="+r.gitHubRepo) // it might pick another remote than origin
	}

	return cmd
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
		Tag   string `json:"tag_name"`
		URL   string `json:"html_url"`
		Body  string
		Draft bool
	}
	if err := json.Unmarshal([]byte(out), &releases); err != nil {
		return fmt.Errorf("gh api: %w", err)
	}

	for _, found := range releases {
		switch {
		case found.Tag != r.version:
			continue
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

// publish creates the release on GitHub, for the tag that is there.
func (r *release) publish(ctx context.Context) (string, error) {
	cmd := r.command(ctx, "gh", "release", "create", r.version, "--verify-tag", "--title", r.version,
		"--notes-file", "-")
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
	out, err := r.combined(ctx, "git", "push", "--no-follow-tags", remote, "refs/heads/"+branch)
	if err != nil {
		return out, errors.New("git did not push main, as it says above. Put that right. " + again)
	}

	return "", nil
}

// pushTag tags the commit with the notes, and pushes the tag. If the push fails, it deletes a tag that it has just
// created, so that the tag can go on a commit that fixes the cause.
func (r *release) pushTag(ctx context.Context) (string, error) {
	if !r.tagged {
		// By itself, git takes out each line that starts with #, such as a Markdown heading. The config says whether it
		// signs the tag, for which -F has to be there without -a.
		cmd := r.command(ctx, "git", "tag", "--cleanup=verbatim", "-F", "-", r.version, r.commit)
		cmd.Stdin = strings.NewReader(r.notes)

		if out, err := cmd.CombinedOutput(); err != nil {
			return string(out), errors.New("git did not create the tag, as it says above. Put that right. " + again)
		}
	}

	out, err := r.combined(ctx, "git", "push", "--no-follow-tags", remote, "refs/tags/"+r.version)
	if err == nil {
		return "", nil
	}

	if !r.tagged {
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
	out, err := r.combined(ctx, "mise", "run", TryTask, r.version)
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

// gitHubRepo returns the owner and name of the repository on github.com that the URL of a remote names. It returns
// nothing for another host, which may be an alias in the config of ssh that only gh can resolve.
func gitHubRepo(remoteURL string) string {
	at := regexp.MustCompile(`^(?:\w+://)?(?:[^@/]+@)?(?:ssh\.)?github\.com(?::\d+/|[:/])/*([^/]+/[^/]+?)(?:\.git)?/*$`)
	if m := at.FindStringSubmatch(remoteURL); m != nil {
		return m[1]
	}

	return ""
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

	if err := r.findTag(ctx, refs); err != nil {
		return nil, err
	}

	if err := r.findRelease(ctx); err != nil {
		return nil, err
	}

	var tasks []struct{ Name string }

	out, err := r.output(ctx, "mise", "tasks", "ls", "--hidden", "--json")
	if err == nil {
		err = json.Unmarshal([]byte(out), &tasks)
	}

	r.hasTry = slices.ContainsFunc(tasks, func(t struct{ Name string }) bool { return t.Name == TryTask })

	return r, err
}

// sameNotes compares notes without their line ends, which a web page may change, and the space around them.
func sameNotes(a, b string) bool {
	plain := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	return plain(a) == plain(b)
}
