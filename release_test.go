package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/fwilkerson/jig/capture"
)

func TestRelease(t *testing.T) {
	t.Parallel()

	s := newShop(t)
	s.endCI("success")
	s.release("a release", false, "jig: v0.5.0 is out, and try-release passed. See https://github.com/ada/shop/releases/tag/v0.5.0\n")
	s.did("push refs/heads/main", "gh runs", "push refs/tags/v0.5.0", "gh release create", "try v0.5.0")

	if got := s.git("--git-dir="+s.remote, "for-each-ref", "--format=%(contents)", "refs/tags/v0.5.0"); got != notes+"\n" {
		t.Errorf("the tag holds\n%s\nwant\n%s", got, notes)
	}

	if got := s.git("--git-dir="+s.remote, "rev-parse", "main", "v0.5.0^{commit}"); got != strings.Repeat(s.git("rev-parse", "HEAD"), 2) {
		t.Errorf("main and the tag are on\n%s\nwant both on HEAD", got)
	}

	github := repo{T: t, dir: s.github}
	if got := github.read("releases.json"); !strings.Contains(got, fmt.Sprintf("%q", notes)) {
		t.Errorf("GitHub has the releases\n%s\nwant one with the notes\n%s", got, notes)
	}
}

// TestReleaseFiles stops the release of a project with files at each step that these add.
func TestReleaseFiles(t *testing.T) {
	t.Parallel()

	s := newShop(t)
	temp := t.TempDir()
	s.env = append(s.env, "TMPDIR="+temp)

	// The build fails if it sees more than the tag, and leaves a folder that only a chmod lets anyone delete.
	s.write("build.sh", "#!/bin/sh\necho \"build $1\" >>\"$FAKE_GITHUB/log\"\n"+
		endsJig("build")+
		"test \"$(git describe --dirty) $(git status --short --ignored)\" = \"$1 \" || exit 1\n"+
		"mkdir cache && touch cache/mod && chmod 500 cache\n"+
		"cat \"$FAKE_GITHUB/broken build\" 2>/dev/null && exit 1\necho arm >\"$2/shop_arm64\"\necho amd >\"$2/shop_amd64\"\n")
	s.write("mise.toml", s.read("mise.toml")+"\n[tasks.build-release]\nrun = \"./build.sh\"\n")
	s.write(".gitignore", "dist\n")
	s.git("add", "build.sh", "mise.toml", ".gitignore")
	s.git("commit", "-q", "-m", "build the files of a release")
	s.write("dist", "old\n")
	s.endCI("success")

	release := func(state string, fails bool, want string, did ...string) {
		t.Helper()
		s.release(state, fails, want)
		s.did(did...)

		if left, err := os.ReadDir(temp); err != nil || len(left) > 0 {
			t.Errorf("%s: jig release left %v (%v), want nothing", state, left, err)
		}

		if trees := s.git("worktree", "list"); strings.Count(trees, "\n") != 1 {
			t.Errorf("%s: jig release left a worktree:\n%s", state, trees)
		}
	}
	tags := s.tags()

	s.setGitHub("end build", "now")
	release("someone ends the build", true, "someone ended the command", "push refs/heads/main", "gh runs", "build v0.5.0")
	s.leftNoProcess()

	if got := s.tags(); got != tags {
		t.Errorf("the tags are %s after someone ended the build, want %s", got, tags)
	}

	s.setGitHub("broken build", "the archive has no license\n")
	release("the build fails", true, "the archive has no license\n", "gh runs", "build v0.5.0")

	s.setGitHub("broken build", "")
	s.git("commit", "-q", "--allow-empty", "-m", "fix the build")
	s.endCI("success")
	s.setGitHub("down", "HTTP 502: Server Error\n")
	release("gh fails", true, "HTTP 502", "push refs/heads/main", "gh runs", "build v0.5.0", "push refs/tags/v0.5.0",
		"gh release create shop_amd64 shop_arm64")

	s.setGitHub("down", "")
	s.setGitHub("releases.json", `[{"tag_name": "v0.5.0", "draft": true, "url": "https://api.github.com/repos/ada/shop/releases/7", `+
		`"html_url": "https://github.com/ada/shop/releases/tag/untagged-7"}]`)
	release("someone ended gh while it uploaded", true, "gh api --method DELETE https://api.github.com/repos/ada/shop/releases/7,")

	s.setGitHub("releases.json", "")
	s.git("tag", "-d", "v0.5.0") // as in a clone that did not push it
	release("the tag is out", false, "jig: v0.5.0 is out with 2 files, and try-release passed. ", "build v0.5.0",
		"gh release create shop_amd64 shop_arm64", "try v0.5.0")
	release("the release is out", false, "jig: v0.5.0 is out, and try-release passed. ", "try v0.5.0")
}

// TestReleaseGoesOn stops one release at each step, and puts right each time what stopped it.
func TestReleaseGoesOn(t *testing.T) {
	t.Parallel()

	s := newShop(t)
	fix := func(what string) {
		s.write("cart.go", "package shop\n\n// "+what+"\n")
		s.git("commit", "-q", "-a", "-m", what)
	}

	s.setGitHub("end push", "now")
	s.release("someone ends it while a hook runs", true, "stopped at push main: ")
	s.did("push refs/heads/main")
	s.leftNoProcess()

	s.setGitHub("interrupt", "")
	s.release("someone ends it while CI runs", true, "stopped at CI: ")
	s.did("push refs/heads/main", "gh runs")

	s.endCI("failure")
	s.release("CI fails", true, "https://github.com/ada/shop/actions/runs/1")
	s.did("gh runs")

	fix("what CI found")
	s.endCI("success")
	s.setGitHub("refuse", "the journey through the checkout fails\n")
	s.release("a hook refuses the tag", true, "the journey through the checkout fails\n")
	s.did("push refs/heads/main", "gh runs", "push refs/tags/v0.5.0")

	fix("what the hook found")
	s.endCI("success")
	s.setGitHub("refuse", "")
	s.setGitHub("down", "HTTP 502: Server Error\n")
	s.release("gh fails", true, "HTTP 502: Server Error")
	s.did("push refs/heads/main", "gh runs", "push refs/tags/v0.5.0", "gh release create")

	tag := s.git("ls-remote", "origin")

	s.setGitHub("down", "")
	s.setGitHub("broken", "v0.5.0 does not start\n")
	s.release("the release does not work", true, "v0.5.0 does not start\n")
	s.did("gh release create", "try v0.5.0")

	s.setGitHub("broken", "")
	s.release("only the try is left", false, "jig: v0.5.0 is out, and try-release passed. ")
	s.did("try v0.5.0")

	if got := s.git("ls-remote", "origin"); got != tag {
		t.Errorf("the remote has\n%s\nafter the last runs, want still\n%s", got, tag)
	}
}

func TestReleaseRefuses(t *testing.T) {
	t.Parallel()

	base := newShop(t)
	base.endCI("success") // so that a release that nothing refuses goes on at once, and shows in what it did

	for state, tc := range map[string]struct {
		change  func(shop)
		version string
		says    string
	}{
		"another branch":      {func(s shop) { s.git("switch", "-q", "-c", "cart") }, "v0.5.0", "this is cart"},
		"a change to a file":  {func(s shop) { s.write("cart.go", "package shop // now\n") }, "v0.5.0", "cart.go"},
		"a main that is old":  {func(s shop) { s.pushFromElsewhere() }, "v0.5.0", "lacks commits"},
		"a version too short": {nil, "v0.5", "\"v0.5\""},
		"a prerelease":        {nil, "v0.5.0-rc.1", "\"v0.5.0-rc.1\""},
		"a version below":     {nil, "v0.3.9", "v0.4.0"},
		"a major version":     {nil, "v2.0.0", "/v2"},
		"a tag that is out": {func(s shop) {
			s.git("tag", "-F", "notes.md", "v0.5.0", "v0.4.0")
			s.git("push", "-q", "--no-verify", "origin", "v0.5.0")
		}, "v0.5.0", "choose the next version"},
		"a tag that is only here":   {func(s shop) { s.git("tag", "-F", "notes.md", "v0.5.0", "v0.4.0") }, "v0.5.0", "git tag -d v0.5.0"},
		"a tag with other notes":    {func(s shop) { s.git("tag", "-m", "Cart", "v0.5.0") }, "v0.5.0", "does not hold the notes"},
		"no notes":                  {func(s shop) { s.git("clean", "-q", "--force", "notes.md") }, "v0.5.0", "notes.md"},
		"empty notes":               {func(s shop) { s.write("notes.md", "\n") }, "v0.5.0", "notes.md is empty"},
		"a gh without a login":      {func(s shop) { s.setGitHub("logout", "To get started, please run: gh auth login\n") }, "v0.5.0", "gh auth login"},
		"a draft of the release":    {func(s shop) { s.setGitHub("releases.json", `[{"tag_name": "v0.5.0", "draft": true}]`) }, "v0.5.0", "draft"},
		"other notes on GitHub":     {func(s shop) { s.setGitHub("releases.json", `[{"tag_name": "v0.5.0", "body": "Cart"}]`) }, "v0.5.0", "gh release edit"},
		"a mise.toml that is wrong": {func(s shop) { s.write("mise.toml", "[tasks\n"); s.git("commit", "-q", "-a", "-m", "tasks") }, "v0.5.0", "mise.toml"},
	} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()

			s := base.copy(t)
			if tc.change != nil {
				tc.change(s)
			}

			tags := s.tags()

			out, err := s.jig("release", tc.version, "notes.md")
			if err == nil || !strings.Contains(out, tc.says) || strings.Count(out, "\n") != 1 {
				t.Errorf("jig release = %v, want a failure that says %q in one line:\n%s", err, tc.says, out)
			}

			s.did()

			if after := s.tags(); after != tags {
				t.Errorf("the tags are %s, want them as they were: %s", after, tags)
			}
		})
	}
}

func TestReleaseWithoutCIOrTry(t *testing.T) {
	t.Parallel()

	s := newShop(t)
	s.git("rm", "-q", "-r", "mise.toml", ".github")
	s.git("commit", "-q", "-m", "do less")
	s.release("a project with neither a workflow nor a task that tries a release", false, "There was no CI to wait for")
	s.did("push refs/heads/main", "push refs/tags/v0.5.0", "gh release create")
}

// notes has a heading, which git would leave out as a comment.
const notes = "# Carts\n\nA cart holds 9 items.\n"

// shop is a repository with a remote, a gh that acts by the files in the directory github, and a commit to release
// after v0.4.0. Its hook, that gh and its try-release write what they do in the file log there.
type shop struct {
	repo

	remote, github string
}

// copy returns a shop for t alone, with a remote and a gh of its own.
func (s shop) copy(t *testing.T) shop {
	t.Helper()

	own := shop{s.repo.copy(t), t.TempDir(), t.TempDir()}
	for from, to := range map[string]string{s.remote: own.remote, s.github: own.github} {
		if err := os.CopyFS(to, os.DirFS(from)); err != nil {
			t.Fatal(err)
		}
	}

	own.env = append(own.env, "FAKE_GITHUB="+own.github)
	own.git("remote", "set-url", "origin", own.remote)

	return own
}

// did checks what the runs of jig since the last call did, and in which order.
func (s shop) did(want ...string) {
	s.Helper()

	log, _ := os.ReadFile(filepath.Join(s.github, "log"))
	if got := strings.TrimSpace(string(log)); got != strings.Join(want, "\n") {
		s.Errorf("jig release did\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}

	s.setGitHub("log", "")
}

// endCI has GitHub show a run of CI for HEAD that ended with conclusion.
func (s shop) endCI(conclusion string) {
	s.Helper()
	s.setGitHub("runs-"+strings.TrimSpace(s.git("rev-parse", "HEAD")), `{"workflow_runs": [{"path": ".github/workflows/ci.yml", `+
		`"status": "completed", "conclusion": "`+conclusion+`", "html_url": "https://github.com/ada/shop/actions/runs/1"}]}`)
}

// leftNoProcess checks that the process that [endsJig] started has ended.
func (s shop) leftNoProcess() {
	s.Helper()

	text, _ := os.ReadFile(filepath.Join(s.github, "process"))

	pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil {
		s.Fatalf("nothing ended jig: %v", err)
	}

	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		s.Errorf("jig release left the process %d behind (%v)", pid, err)
	}
}

// pushFromElsewhere has the remote get a commit that this clone does not know.
func (s shop) pushFromElsewhere() {
	s.Helper()

	other := repo{s.T, s.T.TempDir(), s.env}
	other.git("clone", "-q", s.remote, ".")
	other.git("-c", "user.name=Bo", "-c", "user.email=bo@example.com", "commit", "-q", "--allow-empty", "-m", "elsewhere")
	other.git("push", "-q", "origin", "main")
}

// release runs jig release, and checks whether it fails, and that it says want.
func (s shop) release(state string, fails bool, want string) {
	s.Helper()

	out, err := s.jig("release", "v0.5.0", "notes.md")
	if (err != nil) != fails || !strings.Contains(out, want) {
		s.Errorf("%s: jig release = %v with\n%s\nwant failure = %t with\n%s", state, err, out, fails, want)
	}

	// What stands here differs from run to run.
	for from, to := range map[string]string{s.remote: "github.com:ada/shop.git", s.dir: "~/shop"} {
		out = strings.ReplaceAll(out, from, to)
	}

	out = regexp.MustCompile(`(build\.sh v0\.5\.0) .*`).ReplaceAllString(out, "$1 /tmp/jig-release-1/files") // mise cuts it

	capture.Text(s.T, state, "$ go tool jig release v0.5.0 notes.md\n"+regexp.MustCompile(`\b[0-9a-f]{40}\b`).ReplaceAllString(out, "1f0c5e7"))
}

// setGitHub writes a file for the fake gh, the hook or try-release, or deletes it if text is empty.
func (s shop) setGitHub(name, text string) {
	s.Helper()

	path := filepath.Join(s.github, name)
	if text == "" && name != "interrupt" {
		_ = os.Remove(path)
		return
	}

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		s.Fatal(err)
	}
}

// tags lists the tags in the clone.
func (s shop) tags() string {
	files, _ := filepath.Glob(filepath.Join(s.dir, ".git/refs/tags/*"))
	return strings.Join(files, ", ")
}

// endsJig returns a line of a shell script that ends jig once the test has set the file "end <at>" for the fake gh. The
// script waits for a process that it started, which ignores a SIGINT, as each one that a shell starts with & does.
func endsJig(at string) string {
	return "rm \"$FAKE_GITHUB/end " + at + "\" 2>/dev/null && { sleep 9 & echo $! >\"$FAKE_GITHUB/process\"; " +
		"kill -TERM \"$(cat \"$FAKE_GITHUB/jig\")\"; wait; }\n"
}

// fakeGitHub is what gh does in a test, as the files in its directory say.
func fakeGitHub(args []string) {
	dir := os.Getenv("FAKE_GITHUB")
	read := func(name string) string {
		text, _ := os.ReadFile(filepath.Join(dir, name))
		return string(text)
	}
	does := func(what string) {
		f, err := os.OpenFile(filepath.Join(dir, "log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			_, err = f.WriteString(what + "\n")
		}

		if err != nil {
			panic(err)
		}
	}
	fail := func(why string) {
		fmt.Fprint(os.Stderr, why)
		os.Exit(1)
	}

	if why := read("logout"); why != "" {
		fail(why)
	}

	call := strings.Join(args, " ")

	switch {
	case strings.HasPrefix(call, "api repos/{owner}/{repo}/releases?"):
		list := read("releases.json")
		if list == "" {
			list = "[]"
		}

		fmt.Print(list)

		// A script of a test ends jig by this.
		if err := os.WriteFile(filepath.Join(dir, "jig"), []byte(strconv.Itoa(os.Getppid())), 0o600); err != nil {
			fail(err.Error())
		}
	case strings.HasPrefix(call, "api repos/{owner}/{repo}/actions/runs?"):
		does("gh runs")

		if err := os.Remove(filepath.Join(dir, "interrupt")); err == nil {
			_ = syscall.Kill(os.Getppid(), syscall.SIGINT)
		}

		asked, _ := url.Parse(args[1])

		runs := read("runs-" + asked.Query().Get("head_sha"))
		if runs == "" {
			runs = `{"workflow_runs": []}`
		}

		fmt.Print(runs)
	case strings.HasPrefix(call, "release create v0.5.0 --verify-tag "):
		what := "gh release create"

		for _, arg := range args {
			if _, err := os.Stat(arg); err == nil {
				what += " " + filepath.Base(arg)
			}
		}

		does(what)

		if why := read("down"); why != "" {
			fail(why)
		}

		body, _ := io.ReadAll(os.Stdin)
		at := "https://github.com/ada/shop/releases/tag/v0.5.0"

		list, _ := json.Marshal([]map[string]string{{"tag_name": "v0.5.0", "html_url": at, "body": string(body)}})
		if err := os.WriteFile(filepath.Join(dir, "releases.json"), list, 0o600); err != nil {
			fail(err.Error())
		}

		fmt.Println(at)
	default:
		fail("the fake gh does not know " + call + "\n")
	}
}

func newShop(t *testing.T) shop {
	t.Helper()

	s := shop{newRepo(t), t.TempDir(), t.TempDir()}
	bin := t.TempDir()

	self, err := os.Executable()
	if err == nil {
		err = os.Symlink(self, filepath.Join(bin, "gh"))
	}

	if err != nil {
		t.Fatal(err)
	}

	s.env = append(s.env, "FAKE_GITHUB="+s.github, "PATH="+bin+":"+os.Getenv("PATH"))

	s.write("cart.go", "package shop\n")
	s.write(".github/workflows/ci.yml", "on: push\njobs: {}\n")
	s.write("mise.toml", "[tasks.try-release]\nrun = \"./try.sh\"\n")
	s.write("try.sh", "#!/bin/sh\necho \"try $1\" >>\"$FAKE_GITHUB/log\"\ncat \"$FAKE_GITHUB/broken\" 2>/dev/null && exit 1\nexit 0\n")
	s.git("init", "-q", "--bare", "-b", "main", s.remote)
	s.git("branch", "-M", "main")
	s.git("remote", "add", "origin", s.remote)
	s.git("add", "-A")
	s.git("commit", "-q", "-m", "set up")
	s.git("tag", "v0.4.0")
	s.git("push", "-q", "origin", "main", "v0.4.0")

	s.write("cart.go", "package shop\n\nconst most = 9\n")
	s.git("commit", "-q", "-a", "-m", "limit the cart")
	s.write("notes.md", notes)
	s.write(".git/hooks/pre-push", "#!/bin/sh\nwhile read -r _ _ ref _; do\n\techo \"push $ref\" >>\"$FAKE_GITHUB/log\"\n"+
		"\tcase $ref in refs/tags/*) cat \"$FAKE_GITHUB/refuse\" 2>/dev/null && exit 1 ;; esac\ndone\n"+endsJig("push")+"exit 0\n")

	return s
}
