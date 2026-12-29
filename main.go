// Command jig holds a Go repository to one standard: a commit fixes what a tool can fix, and one check says whether the
// rest is right. It brings the config of golangci-lint, rumdl, lefthook and mise, and adds what they lack: an order of
// declarations, and a list of the messages that a program shows its users.
//
//	$ GOTOOLCHAIN=auto go run github.com/fwilkerson/jig@latest init
//	$ mise run check
//
// # Commands
//
//	jig init              set this repository up, or bring it up to date after an upgrade of jig
//	jig check             check the whole repository, and change nothing
//	jig fix [file ...]    fix what a tool can in the files you name, or in all
//	jig test [argument ...]
//	                      run the tests alone, as jig check does; it takes what go test takes, such as a package
//	jig sort [-l] [path ...]
//	                      put the declarations of each Go file in order; with -l, only list the files that are not
//	jig strings           list each message that the program shows, and the capture that shows it
//	jig once <range|dir>  list each private function with one caller that a change touches, or that a package has
//	jig release <version> <notes file>
//	                      release the last commit of main on GitHub, or go on where that stopped
//	jig hook              fix and check the staged files; git runs it before each commit
//
// jig init adds jig to go.mod as a tool, so from then on a project runs its own version with go tool jig.
//
// # Files
//
// jig init writes these files, and writes them again after an upgrade of jig. Do not change them:
//
//	.config/jig/golangci.yml
//	.config/jig/lefthook.yml
//	.config/jig/rumdl.toml
//	.config/mise/conf.d/jig.toml
//	.claude/skills/legible/SKILL.md
//
// The last is the skill of the section Legible code below. If the project has a skill or a command legible that jig did
// not write, jig init leaves that alone and writes none. If a .gitignore of the project has git ignore the file, jig
// check passes without it.
//
// What a project adds goes in files that jig init leaves alone. It writes lefthook.yml and .rumdl.toml if there are
// none:
//
//	.golangci.yml    linters of the project's own. jig check runs golangci-lint with it too
//	.rumdl.toml      Markdown settings, such as files to exclude
//	lefthook.yml     jobs for git's hooks, and what lefthook prints
//	mise.toml        tasks and tools
//
// If there is a directory .idea, jig init also has GoLand show what jig's linters find, and jig check says nothing of
// it. jig init changes only these settings, and keeps the rest of each file:
//
//	.idea/golinter.xml
//	                 the config and that all linters run, while the file does not name jig's config
//	.idea/inspectionProfiles/Project_Default.xml
//	                 that golangci-lint is on, while the file says neither on nor off. A project that uses another
//	                 profile keeps it as it is
//
// # Check
//
// jig check runs go mod tidy -diff, jig sort -l, golangci-lint, rumdl and the tests at the same time, and exits 1 if
// one of them finds a problem. It takes golangci-lint and rumdl from mise. It also fails if one of jig's own files is
// not as this version of jig writes it.
//
// What it prints is for an agent, unless stdout is a terminal and AI_AGENT is not set. An agent gets one line if all is
// well. Otherwise it gets what failed once all checks have ended: first what go test prints of the packages that fail,
// then what the other checks found, and last a line that names the checks that failed.
//
// A person at a terminal gets a line for each check as it ends, and below them the problems of each check. They are in
// colour unless NO_COLOR is set.
//
// # Commit hook
//
// The hook fixes the files of the commit, as jig fix does, and adds the fixes to it. That holds for git commit with the
// names of files too. It stops the commit at what jig cannot fix.
//
// The hook prints nothing for a commit that passes. For one that it stops, it prints what the job that failed printed.
// To have lefthook print more, set output or colors in lefthook.yml, and run go tool jig init. That takes the setting
// out of jig's own file, which would override yours.
//
// # Tests
//
// Go does not run the tests of a package again if they passed with the same code, the same files and the same
// variables. jig check and jig test make that hold in each checkout, shell, git hook and CI job of one machine. They
// run go test -trimpath, and the tests see only these variables:
//
//   - what mise env prints for the project, such as each variable under [env] in mise.toml
//   - HOME, GOCACHE, GOENV, GOMODCACHE, GOPATH, GOROOT and MISE_DATA_DIR
//   - MISE_CONFIG_DIR and MISE_STATE_DIR, if mise keeps these elsewhere than usual
//   - PATH, with go, the project's tools, mise and its shims, and the directories of the system and of Homebrew
//   - JIG_CAPTURE, for package capture
//
// So a test that needs another variable fails until mise.toml sets it. That may take the value from the shell:
//
//	[env]
//	SHOP_DB = "{{env.SHOP_DB}}"
//
// If a failed run prints the name of a variable that the shell sets and the tests do not see, jig says so below. It
// does the same where a command is not on the PATH of the tests. It cannot tell where the output shows neither.
//
// The go that builds the tests sees no more than they do. Keep a setting of its own, such as GOFLAGS or GOPRIVATE,
// under [env] too, or have go env -w save it for all projects.
//
// This runs the tests of one package, and jig check then does not run them again:
//
//	$ go tool jig test ./store
//
// With no argument, jig test runs all, and prints as jig check does. With any, it prints what go test does. Of the
// flags of go test, only a run without any counts for jig check.
//
// Both also write the captures of the tests that pass, for package [github.com/fwilkerson/jig/capture]. Go keeps what a
// test reports with its result, so they write a capture that is missing or wrong without running the test again.
//
// jig reads what go test -json prints, and shows it as go test does without that flag. Go drops the escape character
// there, so a colour that a test prints shows as [31m.
//
// Go does run a test again in a new checkout if it opens a file of its module, since Go goes by the file's path and
// time. Embed a file that a test only reads to avoid that.
//
// Under -trimpath, runtime.Caller gives a path that starts with the module's, and not with the checkout's. So find a
// file from the working directory, which is that of the test's package.
//
// # Long comments
//
// jig fix and the hook wrap a paragraph of a // comment where one of its lines is over 120 columns. A paragraph
// without such a line stays as it was written. A list keeps its form, and go doc shows the same text.
//
// These stay as they are, and golangci-lint then finds the long line:
//
//   - a comment behind code, and one between /* and */
//   - code, a directive, a marker such as +optional or @Param, a heading, a table, and C code for cgo
//   - a paragraph with a word that is too long for a line, such as a URL
//   - a paragraph right above a line that spaces indent, unless both belong to one list
//
// In a test file, a line may be long, and jig wraps no comment.
//
// # Order of declarations
//
// A file shows first what other packages can use, and below it how that works. Names sort as plain strings, so URL
// comes before Update. The public half holds:
//
//  1. Constants and variables, as they were written.
//  2. Enums, by name. An enum is a type with constants, which go right below it: a const block whose first line names
//     the type.
//  3. Other types, by name.
//  4. In a test file, the functions that go test runs, by name.
//  5. The constructors and public methods of public types, grouped by the name of their type. In a group, the
//     constructors come first. Each kind sorts by name.
//  6. Other public functions, by name.
//
// In a main package, each init comes next, as they were written, then main. The private half holds:
//
//  1. Constants and variables, as they were written.
//  2. Enums, by name.
//  3. Other types, by name.
//  4. Methods, grouped by the name of their type: the private methods of a public type, and all methods of a private
//     one.
//  5. Functions, by name. In a package other than main, init is one of them.
//
// A block of constants, variables or types is public if any of its names is. An enum is public if its type is, or any
// of its constants.
//
// A constructor is a function whose name starts with New, such as NewCart. Its first result is a public type of the
// same file, such as Cart or *Cart.
//
// To move a variable can change when Go sets it. Go sets package variables that do not depend on each other as they are
// written, so a public one is now set before a private one that stood above it. That matters only where setting one has
// an effect that another sees, such as var id = next() where next counts its calls. Put such variables in one var
// block, which keeps its order.
//
// A comment right above a declaration, or on its last line, moves with it. A comment above the first declaration stays
// at the top of the file if a blank line follows it.
//
// Any other comment that stands alone keeps jig sort from fixing the order, since jig cannot tell which declaration the
// comment is about. jig sort lists the comment's line with what to do about it, and exits 1.
//
// jig sort reads each directory or Go file you name, or the working directory if you name none. In a directory, it
// skips generated files, each directory named testdata or vendor, and each name that starts with . or _.
//
// # Messages
//
// jig strings lists each message in the code of the module, with its file and line. A capture is a file that package
// [github.com/fwilkerson/jig/capture] writes, and that shows the message as a user sees it:
//
//	order/order.go:31: "no order %d", shown in testdata/shown/TestRefund.txtar
//	order/page.go:12: "Your bag is empty.", in no capture
//
// A message that no capture shows is no problem. After the list, jig strings names each capture whose test is gone.
//
// A message is a string constant with a letter in it, in a Go file that is neither a test nor generated. The code
// passes the message, alone or joined to other text, to one of these:
//
//   - a func of fmt, log or testing that prints, such as fmt.Errorf
//   - errors.New, http.Error, and a usage of package flag
//   - panic, print and println
//   - Text or Textf of maragu.dev/gomponents
//   - a func of your module that passes its parameter, or a field, on to one of these
//
// The list misses what the code passes to log/slog, to io.WriteString or to another HTML library, and a message that a
// local variable holds first.
//
// A capture shows a message when one call of capture.Text or capture.Page saved it, with anything in place of a verb
// such as %d. The capture may be of any package, so a message such as "pending" can match by chance.
//
// To leave out a message that no user sees, write the comment //jig:internal at the end of its line, or alone on the
// line above.
//
// # Functions with one caller
//
// jig once lists the private functions and methods that one place calls, so that a reader can ask of each whether it is
// worth the hop:
//
//	$ go tool jig once main...HEAD
//	order/order.go:31: Order.addTax, called at order/order.go:58 in Order.total
//
// The list is where to look, and no list of problems, so jig check does not run it.
//
// jig once takes a range of commits, and lists the functions that the range adds or changes. The Go files in the
// checkout must be as the range ends. With one commit, it compares that with the files in the checkout. It also takes
// the directory of a package, and lists all of its functions with one caller. It ignores a comma after either, so that
// you can copy them out of a sentence.
//
// Calls in tests do not count. The list leaves out a function that only moved, one that the code also uses without a
// call, such as a callback, and those in generated files. The code must compile. After the list, jig once names each
// file that go does not build on this system.
//
// # Legible code
//
// The skill legible has Claude Code read changed Go code as someone who sees it for the first time. It raises names,
// comments and small functions that would make that reader stop, each with what to have instead, and changes nothing.
// jig once tells it which functions to look at. It takes the same range of commits or directory:
//
//	/legible main...HEAD
//
// A look runs a model at a high effort: with Claude Opus 5.6, a change of 100 to 400 lines took about two minutes and
// $0.60, and a package $0.60 to $1.60. So it is no part of jig check. A session runs the skill where you type it, or
// where the project asks for it, for which the README has a text. jig init does not change the project's CLAUDE.md.
//
// # Release
//
// jig release takes the last commit of main to a release that is out and tried. You choose the version, and write the
// notes in a file:
//
//	$ go tool jig release v0.5.0 notes.md
//	jig: v0.5.0 is out, and try-release passed. See https://github.com/ada/shop/releases/tag/v0.5.0
//
// It does these steps on your machine, so git's hooks run:
//
//  1. It pushes main to the remote origin.
//  2. It waits until each workflow on GitHub that this push starts has passed. It reads from their files which do.
//  3. It creates an annotated tag that holds the notes. The config of git says whether git signs it.
//  4. It runs the mise task build-release, which builds the files of the release.
//  5. It pushes the tag.
//  6. It creates the release on GitHub with gh, with the same notes and the files.
//  7. It runs the mise task try-release with the version, as in mise run try-release v0.5.0. The task has to fail if
//     the published version does not work.
//
// Where a step fails, it says why and what to do, and exits with 1. The same command then goes on from there: it looks
// at what is on the remote and on GitHub, and does only what is missing. It always runs try-release.
//
// If someone ends jig release, each process of a task gets a SIGTERM, and is killed if it still runs 5 seconds later. A
// task has no terminal, so it cannot ask for anything there.
//
// Before the first step, it checks all that it can: the branch, changes that are not committed, commits that main
// lacks, the version, the notes and the login of gh. It never moves or deletes a tag or a release that is out. If the
// build or the push of a new tag fails, it deletes the tag in the clone, so that the tag can go on the commit that
// fixes the cause.
//
// A project without a workflow or without try-release gets its release too, and the output says what it went without.
// If workflows start only for some paths, and none starts within 5 minutes, there is no CI to wait for either.
//
// # Files of a release
//
// A project whose release has files, such as a program for each system, builds them in the mise task build-release:
//
//	[tasks.build-release]
//	run = "./build.sh"
//
// jig release runs it as mise run build-release v0.5.0 /path/of/a/folder. The folder is empty, and each file that the
// task leaves there goes on the release. The task fails if it leaves none, an empty file or a folder. The last line of
// jig release then says how many files there are:
//
//	jig: v0.5.0 is out with 2 files, and try-release passed. See https://github.com/ada/shop/releases/tag/v0.5.0
//
// The task runs in a clean checkout of the tag, which jig deletes afterwards. So it sees no file that git does not
// track, and go build stamps the program with the version. mise trusts the config there.
//
// Nobody sees the release before it has all files: gh uploads them to a draft, and then publishes that. If someone ends
// gh meanwhile, the draft can stay. jig release then stops, and says how to delete it.
//
// The build runs on your machine, and not on GitHub. There it would take longer and fail more often, and could not add
// a file to a release that is immutable. So a workflow of the project that creates the release or builds its files has
// to go.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/fwilkerson/jig/internal/once"
	"github.com/fwilkerson/jig/internal/order"
	"github.com/fwilkerson/jig/internal/prose"
	"github.com/fwilkerson/jig/internal/release"
	"github.com/fwilkerson/jig/internal/setup"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("jig: ")

	flags := flag.NewFlagSet("jig", flag.ExitOnError)
	flags.Usage = func() { _, _ = fmt.Fprint(os.Stderr, usage) }
	_ = flags.Parse(os.Args[1:]) // it exits on an error

	command, args := flags.Arg(0), []string(nil)
	if flags.NArg() > 0 {
		args = flags.Args()[1:]
	}

	// go test reads what follows, flags too.
	if command == "test" {
		exit(setup.Test(args, os.Stdout, os.Stderr, style()))
	}

	// Only sort takes a flag.
	list := false
	if command == "sort" {
		flags.BoolVar(&list, "l", false, "")
	}

	_ = flags.Parse(args)

	takes := map[string]int{"once": 1, "release": 2}
	if command != "sort" && command != "fix" && flags.NArg() != takes[command] {
		command = ""
	}

	var err error

	switch command {
	case "init":
		err = setup.Init(version(), jigMise, os.Stdout)
	case "check":
		err = setup.Check(jigMise, os.Stdout, style())
	case "fix":
		err = setup.Fix(flags.Args(), os.Stdout)
	case "sort":
		err = sortFiles(flags.Args(), list)
	case "strings":
		err = listMessages()
	case "once":
		// /legible passes on the first word that it was given, and kiln puts a comma and a sentence after the range.
		err = listCalledOnce(strings.TrimSuffix(flags.Arg(0), ","))
	case "release":
		signals := []os.Signal{os.Interrupt, syscall.SIGQUIT, syscall.SIGTERM}
		// A terminal that someone closes sends SIGHUP. Under nohup it is ignored, and has to stay so.
		if !signal.Ignored(syscall.SIGHUP) {
			signals = append(signals, syscall.SIGHUP)
		}

		ctx, stop := signal.NotifyContext(context.Background(), signals...)
		err = release.Run(ctx, flags.Arg(0), flags.Arg(1), os.Stdout, style())

		stop()
	case "hook":
		err = setup.Hook(os.Stdout)
	default:
		flags.Usage()
		os.Exit(2)
	}

	exit(err)
}

const usage = `usage: go tool jig <command>

  init                 set this repository up, or bring it up to date after an upgrade of jig
  check                check the whole repository, and change nothing
  fix [file ...]       fix what a tool can in the files you name, or in all
  test [argument ...]  run the tests alone, as check does; it takes what go test takes, such as a package
  sort [-l] [path ...] put the declarations of each Go file in order; with -l, only list the files that are not
  strings              list each message that the program shows, and the capture that shows it
  once <range|dir>     list each private function with one caller that a change touches, or that a package has
  release <version> <notes file>
                       release the last commit of main on GitHub, or go on where that stopped
  hook                 fix and check the staged files; git runs it before each commit

go doc github.com/fwilkerson/jig says more.
`

// jigMise is the content of mise.toml, which sets the version of each tool that jig brings to a project. No package
// below the root can embed it.
//
//go:embed mise.toml
var jigMise string

// exit ends the program with the status that err asks for.
func exit(err error) {
	if errors.Is(err, setup.ErrFound) {
		os.Exit(1)
	}

	if err != nil {
		log.Fatal(err)
	}

	os.Exit(0)
}

func listCalledOnce(where string) error {
	find := once.Changed
	if info, err := os.Stat(where); err == nil && info.IsDir() {
		find = once.In
	}

	list, err := find(where)
	if errors.Is(err, once.ErrNoCode) {
		fmt.Printf("There is no Go code outside of tests in %s.\n", where)
		return nil
	}

	if err != nil {
		return err
	}

	if len(list.Functions) == 0 {
		fmt.Printf("No private function in %s has just one caller.\n", where)
	}

	for _, f := range list.Functions {
		fmt.Printf("%s:%d: %s, called at %s:%d", f.Path, f.Line, f.Name, f.CallPath, f.CallLine)

		if f.Caller != "" {
			fmt.Printf(" in %s", f.Caller)
		}

		fmt.Println()
	}

	for _, path := range list.Unbuilt {
		fmt.Printf("%s: go does not build this file here, so its functions are not in the list.\n", path)
	}

	return nil
}

func listMessages() error {
	messages, err := prose.Messages(".")
	if err != nil {
		return err
	}

	for _, m := range messages {
		where := "in no capture"
		if m.Capture != "" {
			where = "shown in " + m.Capture
		}

		fmt.Printf("%s:%d: %q, %s\n", m.Path, m.Line, m.Text, where)
	}

	stale, err := prose.Stale(".")
	for _, path := range stale {
		fmt.Printf("%s: no test of its package has the name of this capture. Delete the file, or rename it for the "+
			"test that writes it now.\n", filepath.ToSlash(path))
	}

	return err
}

func sortFiles(roots []string, list bool) error {
	if len(roots) == 0 {
		roots = []string{"."}
	}

	var found error

	for _, root := range roots {
		err := order.Walk(root, func(path string, src []byte) error {
			sorted, problem, err := order.Sort(path, src)
			if err != nil || problem == nil {
				return err
			}

			if problem.Fixed && !list {
				return os.WriteFile(path, sorted, 0o644)
			}

			fmt.Printf("%s:%d: %s\n", path, problem.Line, problem.Msg)

			found = setup.ErrFound

			return nil
		})
		if err != nil {
			return err
		}
	}

	return found
}

// style tells who reads what jig prints. A person does at a terminal, unless an agent runs there: Claude Code sets
// AI_AGENT for what its sessions start. It sets CLAUDECODE too, but an IDE may set that where its user types.
func style() setup.Style {
	info, err := os.Stdout.Stat()
	person := err == nil && info.Mode()&os.ModeCharDevice != 0 && os.Getenv("AI_AGENT") == ""

	return setup.Style{Person: person, Color: person && os.Getenv("NO_COLOR") == ""}
}

// version returns the version that go run or go install fetched this command at, or an empty string for a build from a
// checkout, which no other project can fetch.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Path != "github.com/fwilkerson/jig" || info.Main.Sum == "" {
		return ""
	}

	return strings.TrimSpace(info.Main.Version)
}
