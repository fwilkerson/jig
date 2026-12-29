# jig

One standard for each Go project. A commit fixes what a tool can fix, and one check says whether the rest is right:

```text
jig init      sets a repository up, and brings it up to date after an upgrade of jig
git commit    puts declarations in order, spaces statements, wraps Markdown and comments, and stops at a mistake
jig check     runs every check: golangci-lint, the order of declarations, rumdl, go mod tidy, go test
jig test      runs the tests alone, as jig check does, so that a pass counts for both
jig strings   lists each message that the program shows its users, and the capture that shows it
jig once      lists each private function with one caller that a change touches
jig release   takes main to a release on GitHub that was tried, and goes on where it stopped
```

An agent gets brief output: one line if all is well, or else only what failed. At your own terminal, you get a line for
each check, and colour.

golangci-lint, rumdl, lefthook and mise do most of the work. jig brings one config for them, and adds the order of
declarations and the list of messages, which none of them has. That order puts what other packages can use at the top of
a file, and how it works below. `go doc github.com/fwilkerson/jig` states it, and is jig's contract.

## Set a project up

You need macOS or Linux, Go 1.21 or later, and [mise](https://mise.jdx.dev), which installs the other tools. Run this at
the root of a git repository that is a Go module:

```sh
GOTOOLCHAIN=auto go run github.com/fwilkerson/jig@latest init
mise run check
```

`jig init` lists each file it wrote and what is left for you to do. It changes no config of your own. Commit the files.

To upgrade jig, run the same command again. It moves `go.mod` to the new version too. Where something else raised the
version in `go.mod`, such as a bot, run `GOTOOLCHAIN=auto go tool jig init`, which keeps that version. `jig check`
fails until you do.

A new jig may need a newer Go than your project has. `GOTOOLCHAIN=auto` has Go fetch that for this one command, also
where your own setting is `local`. `jig init` then gives the project that Go, in `go.mod` and through mise.

Each new clone needs the git hook, so run `go tool jig init` once there. Apart from GoLand's setting, if you
use that, and the skill `legible`, if git ignores it, it writes nothing else.

## See problems in your editor

If the project has a directory `.idea`, as each that was open in GoLand has, `jig init` has GoLand run jig's linters as
you type. If you open the project in GoLand later, run `go tool jig init` again. It changes these two files:

- `.idea/golinter.xml`, while that names another config or none. So you can turn on "Only fast linters" afterwards.
- `.idea/inspectionProfiles/Project_Default.xml`, while that says neither on nor off for the inspection "Warnings from
  'golangci-lint'", which GoLand has off at first. If you chose another profile for the project, turn it on there.
  Where the file is missing, jig starts one with GoLand's defaults, and not with what you changed in the profile of the
  IDE.

In another editor, give golangci-lint this config, relative to the root of the project:

```text
.config/jig/golangci.yml
```

An editor takes one config, so it does not show what the rules in your `.golangci.yml` find. `jig check` does.

## Add your own rules

`jig init` writes the files in `.config/jig/`, `.config/mise/conf.d/jig.toml` and `.claude/skills/legible/SKILL.md`
again after each upgrade. Put what is yours in these, which it leaves alone:

| File            | For                                                                        |
|-----------------|----------------------------------------------------------------------------|
| `mise.toml`     | tasks and tools                                                            |
| `lefthook.yml`  | jobs for git's hooks                                                       |
| `.rumdl.toml`   | Markdown settings, such as files to exclude                                |
| `.golangci.yml` | linters. `jig check` and the hook run golangci-lint with this file as well |

This `.golangci.yml` keeps package `store` from importing package `web`:

```yaml
version: "2"

linters:
  default: none
  enable:
    - depguard
  settings:
    depguard:
      rules:
        store:
          files: ["**/store/*.go"]
          deny:
            - pkg: example.com/shop/web
              desc: the store knows no pages
```

## Commit

The hook fixes the staged files, or those that `git commit` names, and adds the fixes to the commit. It stops the commit
where a person or an agent has to decide, such as at an error that the code ignores.

It also stops where it would have to fix a file that is only partly staged, since the fix could move the rest to the
wrong place. Nothing changes then, and the output says what to do.

In Go code, it wraps a paragraph of a comment where a line is over 120 columns. It leaves a long line of code, or a
long comment behind code, to you. `go doc github.com/fwilkerson/jig` says what else it does not wrap.

`mise run fix` fixes the whole repository, or the files you name.

## Test

Tests that passed do not run again for the same content, in any checkout or shell on your machine. To run those of one
package, use `go tool jig test` with what `go test` takes. `jig check` then does not run them again:

```sh
go tool jig test ./store
```

For this, tests see only a few variables, and none that just your shell has. Set what a test needs in `mise.toml`:

```toml
[env]
SHOP_ENV = "test"
SHOP_DB = "{{env.SHOP_DB}}" # from the shell, which has to set it
```

mise asks for trust in such a config. In a new clone, run `mise run check` or `mise trust` first.

Go runs a test again in a new checkout if it opens a file of the module, such as one in `testdata`. Embed a file that
your test only reads, and a pass counts there too:

```go
//go:embed testdata/order.json
var order []byte
```

`go doc github.com/fwilkerson/jig` lists what tests see.

## Save what your program shows

A test saves the text that your program shows its user, with package [`capture`](capture). Then a reviewer or an agent
can read each error and each page as that user would, and a diff shows how the text changed:

```go
func TestRefund(t *testing.T) {
	out, _ := exec.Command("shop", "refund", "42").CombinedOutput()
	capture.Text(t, "a refund of an order that does not exist", "$ shop refund 42\n"+string(out))
}
```

When the test passes, `go tool jig test` and `jig check` write `testdata/shown/TestRefund.txtar` in its package's
directory. Check that file in. They also write it where the test need not run again, so a file that is missing or wrong
is right after the next run. `go test` without jig writes none.

`capture.Page` takes the HTML of a page, and keeps the text that a user sees.

`go tool jig strings` lists every message in the code, and where a capture shows it:

```text
order/order.go:31: "no order %d", shown in testdata/shown/TestRefund.txtar
order/page.go:12: "Your bag is empty.", in no capture
```

Read the list to find wording that you disagree with, or that need not be there. A message in no capture fails nothing.

## Look at small functions

A private function with one caller is worth the hop only where the caller reads better for it. No tool can say where
that is so, but `jig once` lists the functions to look at, for a range of commits or for the directory of a package:

```text
$ go tool jig once main...HEAD
order/order.go:31: Order.addTax, called at order/order.go:58 in Order.total
```

A function in this list is no problem, and `jig check` says nothing of it.

## Have an agent look for what stops a reader

`jig init` gives the project the skill `legible` for [Claude Code](https://code.claude.com/docs). It reads changed Go
code as someone who sees it for the first time, and raises names, comments and small functions that would make that
reader stop. Each find says what to have instead. The skill changes nothing itself. Give it a range of commits, or the
directory of a package:

```text
/legible main...HEAD
```

A look runs a model at a high effort: with Claude Opus 5.6, a change of 100 to 400 lines took about two minutes and
$0.60, and a package $0.60 to $1.60. So `jig check` does not run it. To have each session run it on its own work, put
this in the `CLAUDE.md` of your project, which `jig init` does not change:

```markdown
When you changed Go code outside of tests, commit, and run the skill `legible` once with the range of your work, such as
`main...HEAD`. List in your report each thing that it raised, and whether you fixed it or why not.
```

Where [kiln](https://github.com/fwilkerson/kiln) starts your sessions, leave that out, and name the skill in
`.kiln/kiln.json` instead, as [jig does](.kiln/kiln.json). kiln then asks for each review in turn, so put `/legible`
before one that should see its fixes:

```json
"review": ["/legible", "/code-review medium"]
```

If your project has a skill or a command `legible` of its own, `jig init` leaves that alone and says so. It also says
how to commit the skill where git ignores `.claude/`.

## Release

Choose the version, write the notes in a file, and run this on main:

```text
$ go tool jig release v0.5.0 notes.md
jig: v0.5.0 is out, and try-release passed. See https://github.com/ada/shop/releases/tag/v0.5.0
```

It pushes main, waits for CI, pushes an annotated tag with the notes, creates the release on GitHub, and tries it. This
needs [`gh`](https://cli.github.com) with a login. If it stops, it says why and what to do. Then run the same command
again, and it goes on from there.

To try a release, it runs the mise task `try-release` with the version. Write that task in `mise.toml`, and have it fail
if the published version does not work:

```toml
[tasks.try-release]
run = "go run ./internal/tryrelease"
```

Without the task, the release is out untried, and the output says so.

If your release has files, such as a program for each system, build them in the task `build-release`. It gets the
version and the path of an empty folder, and what it leaves there goes on the release:

```toml
[tasks.build-release]
run = "./build.sh"
```

It runs on your machine, in a clean checkout of the tag and before that is pushed. So a build that fails uses up no
version, and nobody sees the release without its files. A workflow that creates the release or builds its files has to
go.

`go doc github.com/fwilkerson/jig` says what it checks first, and which workflows it waits for.

## License

Copyright 2026 Frank Wilkerson. Licensed under the Apache License, Version 2.0, in [LICENSE](LICENSE).
