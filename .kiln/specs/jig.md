# jig: one standard for each Go project

## Overview

practices becomes **jig**, the tool that holds a workpiece so that each piece comes out the same. One command sets up a
Go repository, and from then on a commit fixes what a tool can fix, and one check says whether the rest is right. kiln
does the work in a repository. jig is what the work has to pass.

The repository starts from what practices had left once other tools' work was taken out of it: `go tool style`, package
`capture`, and `repotest`, whose `Shown` finds messages that no capture shows. This spec turns them into one command,
and adds the shared config of the tools that do the rest: golangci-lint, mise, lefthook and rumdl.

## Goals

- A developer sets up a new Go repository with one command, and brings it up to date with the same command after an
  upgrade of jig.
- Each Go file has one right order of its declarations and one right spacing, and a tool applies both.
- A developer can read the messages that a program shows its users in one list, and see in captures how they look in
  use.
- jig holds nothing that golangci-lint, rumdl, cloc or the go command does.
- This repository holds itself to what it gives others.

## Non-goals

- A score or a limit for complexity, length, parameters or duplicates.
- Checks for languages other than Go and Markdown, and a CI workflow.
- An audit of how messages and comments are worded. The list of messages makes one possible later.
- An agent that judges what no rule can, such as whether two functions should be one. That is the next spec.
- A change to kiln or odh. Both stay on practices v0.17.0 or older until they move.

## Acceptance tests

### 1. A new repository

- **Given**: a Go module with a `main` package, in a git repository with nothing else.
- **When**: the developer runs `jig init`, and then the check that it names.
- **Then**: `jig init` lists each file it wrote and what to run next, the check passes, and a second `jig init` writes
  nothing.

### 2. A commit fixes what a tool can

- **Given**: a repository that `jig init` set up, and a staged Go file with its functions out of order and no blank line
  after its blocks.
- **When**: the developer commits.
- **Then**: the commit holds the file in order and spaced, and the developer had nothing to do. After
  `git commit <file>` the hook fixes the file and asks for the same command again, since git throws away the index of
  such a commit.

### 3. A file that is only partly staged

- **Given**: the same repository, and a file that the hook would fix, which also has changes that are not staged. Try it
  with a Go file whose staged part is out of order, and with a Markdown file whose staged part has a line that is too
  wide.
- **When**: the developer commits.
- **Then**: there is no commit, and the output names the file and says what to do. Every change that was not staged is
  where it was.

### 4. A commit stops at what no tool can fix

- **Given**: the same repository, and a staged Go file that ignores an error.
- **When**: the developer commits.
- **Then**: there is no commit, and the output names the file, the line and the problem.

### 5. An upgrade keeps what the project added

- **Given**: a repository that an older jig set up. Since then the project added a mise task, and a rule that one of its
  packages may not import another.
- **When**: the developer upgrades jig and runs `jig init`.
- **Then**: the shared settings are those of the new jig, and the task and the rule are still there and still work.

### 6. A project that has its own setup

- **Given**: a Go repository with a `mise.toml`, a `lefthook.yml`, a `.golangci.yml` and a git hook that jig did not
  write. Its `mise.toml` has a task with the name of one of jig's.
- **When**: the developer runs `jig init`.
- **Then**: nothing that the project wrote is lost, and its git hook still runs. The output says what is left to do by
  hand, and names the task that clashes. The check that it names runs jig's.

### 7. A broken link

- **Given**: a repository that `jig init` set up, whose `README.md` links to a file that is not there.
- **When**: the developer runs the check.
- **Then**: it fails, and names the line and the missing file.

### 8. The messages in one list

- **Given**: a program that shows messages through `fmt.Errorf`, through a function of its own that passes its text on,
  through a constant, and as the text of a web page built with gomponents. A test captures one of them.
- **When**: the developer runs `jig strings`.
- **Then**: it lists each message with its file and line, and tells which one a capture shows.

### 9. The order stays as it is

- **Given**: the Go files of kiln's `main`, which `go tool style` keeps in order.
- **When**: the developer runs `jig sort` on them.
- **Then**: no file changes.

### 10. Captures stay as they are

- **Given**: a test that calls `capture.Text` and `capture.Page`, with the files that practices v0.17.0 wrote for it.
- **When**: the test runs with jig's `capture`.
- **Then**: the files do not change.

## Constraints

### Decisions

- **What jig enforces**: what has one right answer that a tool can apply, such as order and spacing, and what is plainly
  a mistake, such as an ignored error. What takes judgment stays with the authors and their reviewers.
- **The name**: the module is `github.com/fwilkerson/jig`, with one command, `jig`, and one package for others to
  import, `capture`. A project pins it with a `tool` line in `go.mod` and runs `go tool jig`.
- **A message that no capture shows fails nothing.** `jig strings` only says so, and also names each capture whose test
  is gone. A check that fails would have agents write tests to please it: odh holds 296 messages as exceptions to
  today's.
- **What `jig strings` lists**: what today's finder follows, and the text of web pages, which is what `Text` and `Textf`
  of `maragu.dev/gomponents` take. The developer reads the list to find wording that they disagree with, or that need
  not be there. In odh, 46 of the 183 constant texts passed to `g.Text` are in no capture, such as "Your bag is empty.",
  so captures alone do not show them. The doc of the command names what the list misses: `slog`, `io.WriteString`, other
  HTML libraries, and a message that a local variable holds.
- **The mark `//prose:internal` becomes `//jig:internal`**, for a message that no user sees. odh has 74, which it
  renames when it moves.
- **The order of declarations** is the one that `go doc ./cmd/style` states today, and it does not change. It follows
  [Uber's guide](https://github.com/uber-go/guide/blob/master/style.md#function-grouping-and-ordering), and sorts by
  name where Uber asks for rough call order, which no tool can check.
- **The spacing** is `wsl_v5` with its defaults, `nlreturn` with `block-size: 2`, and `whitespace`. The developer chose
  it from samples of kiln's code.
- **The other linters** are golangci-lint's standard set, `unparam`, `modernize`, and `lll` at 120 columns with a tab as
  4, outside tests. The preset `std-error-handling` is on.
- **Three exceptions**: a row of a table may be wider than 120 columns. `lll` cannot see a table, so that is a line
  which starts as a row does: `{`, `"key": ` or `Name: `. `ST1005` is off, since it rejects a message that rightly
  starts with a name, such as "Rex gave no answer". The `QF` checks of staticcheck are off, since they offer another way
  to write code that is right, such as De Morgan's law.
- **Shared files and a project's own are apart.** `jig init` writes `.config/jig/` and `.config/mise/conf.d/jig.toml`
  whole on each upgrade. A project adds to `mise.toml`, `lefthook.yml`, `.rumdl.toml` and `.golangci.yml`, which
  `jig init` leaves alone. golangci-lint cannot join two files, so `jig check` and the hook run it once with each.
- **What the hook does is Go code in the command**, `jig hook`, with tests. `lefthook.yml` and the mise tasks only call
  commands, since Go is easier to read and to test than a script that keeps state or decides on a commit.
- **No limit on complexity**, in the config or as a command. A function is fine if someone can read it once and
  understand all it does. In Go, early returns and error checks make it long without making it hard. In practices,
  agents wrote a package that hid long conditions in a call, only to please a score.
- **A function earns its place by holding a capability that its name tells**, so that a reader opens it only for that.
  How far it sits from its caller does not matter. That is for authors to judge, and no rule checks it. The code here
  was written under a limit on complexity, so join what was split only for that. The clearest case is `findShownVars`,
  `addShownVars`, `addParam` and `addField` in `internal/prose/unshown.go`, which are one loop.
- **A rule that makes code worse is wrong here, not in the project.** It goes or gets another setting in jig, so that no
  project has to bend its code or collect `nolint` lines for it.
- **The blank-line rules and the line width of `style` go**, since golangci-lint covers most of both. It removes the
  blank line between an assignment and its `if` only for an error check, and that is accepted. Package `repotest` goes
  too, and no helper takes its place in this module's own tests.

### Facts

- golangci-lint reads one config file, and [its docs](https://golangci-lint.run/docs/configuration/file/) name no
  setting that includes another. So each project needs a copy of the shared settings. mise and lefthook can both read a
  part of their config from a git repository at a tag ([mise](https://mise.jdx.dev/tasks/task-discovery.html),
  [lefthook](https://lefthook.dev/configuration/remotes/)).
- `golangci-lint fmt` does not apply `wsl_v5` or `nlreturn`, which are linters. `golangci-lint run --fix` does.
- `golangci-lint run --fix` leaves out some problems that it could not fix, so its exit code cannot decide on a commit.
  On kiln it reported 13, and a plain run right after it found 16.
- lefthook puts changes that are not staged back by line number. With `stage_fixed`, a hook that moved a function put
  an unstaged line into another function, and the commit went through (lefthook 2.3.3). Any job that adds or moves lines
  can do this, and not only the sorter: in kiln, a formatter that broke up a staged line moved an unstaged comment.
- `lefthook install` renames a `pre-commit` hook that it did not write to `pre-commit.old`, and git runs it no more.
- A task in a project's `mise.toml` hides one of the same name in `.config/mise/conf.d/`.
- mise asks nobody to trust a `mise.toml` that holds only a version, tools and tasks, with no template, as kiln's says.
  A gate or a session cannot answer such a question.
- A project's `.rumdl.toml` takes the place of the developer's own in `~/.config/rumdl/`, so it has to hold those
  settings too: `MD013` at 120 columns with `reflow`, and `MD060`. `MD057` is the rule that finds broken links.
- The gate runs in a clean checkout with only what git holds, so each tool that the check needs has to install there by
  itself. kiln judges this work by the gate that main holds today, `go vet ./...` and `go test ./...`. A new gate in
  `.kiln/kiln.json` counts only once this has landed, and that change waits for the developer to accept it.

### Limits

- The build cannot publish. The developer creates the GitHub repository, tags and pushes, so until then a project can
  only try jig through a `replace` line.
- `kiln` and `odh` are other repositories. Read them, and change nothing there. The report lists each rule that changes
  for a project that runs `go tool style` of practices today, so that kiln can time its move.
