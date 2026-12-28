# test-cache: tests that passed once do not run again

`jig check` runs `go test ./...` as it finds it, so Go rarely takes a result from its cache. A pass in one checkout
counts for nothing in another, and a session, a commit hook, a terminal and a gate each have variables of their own.
The developer wants this fixed in jig, since it slows down all their Go projects.

## Goals

- Tests that passed do not run again for the same content, wherever the check runs on that machine.
- The tests can be run alone in the same way as the check runs them, for one package too, so that an agent's own run
  counts for the check.
- A project whose tests need a variable names it under `[env]` in its `mise.toml`, and someone whose test fails without
  it learns that from the output.
- The report says what takes the time of a check once all is cached. That was 4.3 seconds on kiln, of which
  golangci-lint took 0.4 to 0.9, and the sorter and rumdl 0.1 each. Mend what is needless and simple to mend.

## Acceptance tests

### 1. The same content elsewhere

- **Given**: two worktrees with the same content, and a check that passed in the first.
- **When**: the check runs in the second, with another `TMPDIR` and a variable that the first did not have.
- **Then**: no package runs its tests again, except one whose tests open a file of the module.

### 2. The tests alone

- **Given**: a package whose tests an agent ran alone, in the way that jig offers.
- **When**: the check runs.
- **Then**: it does not run that package's tests again.

### 3. A test that needs a variable

- **Given**: a project with a test that fails without a variable of its own, which is set where the check runs.
- **When**: the check runs, first as it is, and then with the variable under `[env]` in `mise.toml`, as the
  output says.
- **Then**: the first run fails and says that tests see only some variables, and where to name another. The second
  passes. The output also says that `runtime.Caller` gives no path on disk, the other failure that jig may cause.

### 4. A test that fails

- **Given**: a project with a test that fails, or that no longer compiles.
- **When**: the check runs.
- **Then**: it fails and shows the test's output, as today.

## Constraints

- **Go runs a test again** when the path of its checkout is new, unless it is built with `-trimpath`. It does so too
  when a variable that the test read has changed, or a file of the module that it opened, by path and time. On kiln with
  `-trimpath` alone, a second folder ran none of 8 packages again, and with other variables 7 of 8.
- **kiln has a way that works**, to learn from: the task `test` in its `mise.toml`, and `TestPassedTestsAreNotRunAgain`
  in `internal/checks`. Its tests see only `HOME`, a `PATH` of Go, mise and the system, `GOPATH`, `GOMODCACHE`,
  `GOCACHE` and `MISE_DATA_DIR`. In jig this is Go code, and not shell.
- **mise is where a project names its variables**, and jig gets no setting of its own for it. All of the developer's
  projects have their variables, tasks and tools in mise. So tests see jig's few variables and those that `mise env`
  gives for the project, and nothing else from outside.
- **What `mise env` does** (2026.12.12, tried): it prints what the config sets, with `PATH` and some variables of Go,
  and not what the shell had. In a clone that nobody trusted, it fails on a config with `[env]`. `mise run` trusts the
  config by itself, and a worktree of a trusted repository is trusted. So does `mise exec`, which jig runs first. So
  `mise run check` works there, and so does `go tool jig check`, unless `go` is a shim of mise. Then mise stops before
  jig starts, and says to run `mise trust`.
- **`PATH` is shorter than `mise env` gives it.** Go resolves the links in each path that a test looked at, and with the
  tools of the developer's own mise config on `PATH`, that took 2 seconds of a cached check on kiln. So tests find those
  tools through mise's shims.
- **Files that a test opens stay with each project.** The README says that embedding them makes a pass count elsewhere.
  Package `capture` opens its files too, so a package with captures runs its tests once in each new checkout. The
  developer chose that over captures that go stale when someone edits them.
- **A project with no setting of its own keeps working** after the upgrade, unless its tests read another variable, or
  find files through `runtime.Caller`. Under `-trimpath` that gives no path on disk, and the developer accepts it.
- `kiln` and `odh` are other repositories. Read them, and change nothing there.
- Do not push and do not tag. The report has what the notes of the next release have to say.
- Ask before you change anything else, and file what else you find wrong with `/kiln:bug`.
