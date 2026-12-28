# quiet-check: print for agents, and run the checks at once

## Goals

- An agent that runs jig reads as little as it can: a run that passed costs next to nothing, and a failure shows what to
  fix, and no more. Agents and kiln run jig far more often than the developer does.
- The developer, at their own terminal, sees output made for a person: colours, a clear layout, and how each check went.
- `jig check` takes less time in every project, because its checks run at the same time.
- Each session that works on jig knows both readers, before it adds a message.

## Acceptance tests

### 1. A pass, for an agent

- **Given**: jig, and a scratch clone of kiln, where all checks pass.
- **When**: someone runs `jig check`.
- **Then**: it prints one short line that says so, and exits with 0. Today it prints 26 lines in kiln.

### 2. A failure, for an agent

- **Given**: a project with a file out of order, a lint error, a Markdown error, a failing test, and packages that pass.
- **When**: someone runs `jig check`.
- **Then**: it shows each problem with its file and line, all that the failing test printed, and the last line that
  names the checks that failed. It says nothing of what passed: no `ok`, no `[no test files]`, no `0 issues.` and no
  count.
- **And**: ten runs print the same, apart from times, whichever check ends first.

### 3. A commit

- **Given**: a project that `jig init` set up.
- **When**: someone commits a change that passes, and then one that the hook stops.
- **Then**: the hook prints nothing visible for the first. For the second, it shows what the hook found. Neither holds
  a colour code.

### 4. At a terminal

- **Given**: the projects of tests 1 and 2, and a terminal in which no agent runs.
- **When**: the developer runs `jig check`, and `jig test` without arguments.
- **Then**: each check gets a line as it ends, with a coloured mark for how it went, its name and its time. Below them
  stand the problems, grouped by check, in colour. Last comes what to run next, if there is something to fix.
- **And**: with `NO_COLOR=1` the layout is the same, without a colour code. With `AI_AGENT` set, or through a pipe, the
  output is that of tests 1 and 2.

### 5. Time

- **Given**: a machine as quiet as it gets, with jig from before this work and after it run in turns.
- **When**: `jig check` runs five times each in jig and in the clone of kiln, with nothing changed, and five times in
  jig after a change to `internal/setup`.
- **Then**: the report shows all medians. With nothing changed, about 0.4 seconds less is expected, and no case is
  slower.

### 6. An end from outside

- **Given**: a `jig check` at work, with its tests still running.
- **When**: someone presses ctrl+c, or kiln ends it.
- **Then**: no process that it started stays behind.

## Constraints

- **Two outputs, and jig tells by itself which one to print.** A person reads it if stdout is a terminal and `AI_AGENT`
  is not set. All else gets the output for agents: a pipe, kiln's gate, CI. There is no flag. This replaces the earlier
  "one output for everyone", which the developer turned down.
- **Do not go by `CLAUDECODE`.** Claude Code's docs say that IDE extensions set it in their terminals too, where the
  developer types. Claude Code sets `AI_AGENT` for the programs that its sessions start.
- The two differ in layout only. Both name the same problems, from the same results.
- For a person, take this as the start. The details are yours:

  ```text
  ✓ go mod tidy    0.1s
  ✗ jig sort       0.1s
  ✓ golangci-lint  0.4s
  ✓ rumdl          0.0s
  ✓ go test        3.5s

  jig sort
    cart.go:7  Checkout is out of order: it goes above parse

  Run go tool jig fix to fix what a tool can.
  ```

- For an agent, the output of `go test` stands above the finds of the other checks, and the line that names the failed
  checks last. kiln shows a session only the last 80 lines of a failed gate, and tests can fail at length.
- `jig test` without arguments prints as `jig check` does, in both forms. With any argument it prints what `go test`
  prints, as today. What jig itself has to say of a failure stays on stderr.
- The commit hook is brief for both readers, since git says itself that a commit was made.
- A test passes the same in a session, at a terminal and in CI. So it says itself whether `AI_AGENT` is set for the
  commands that it starts. The developer's sessions now have `NO_COLOR=1` too.
- Exit codes, commands and flags stay as they are. kiln shows what a failed gate printed to the session that has to fix
  it, so a failure must be clear without the rest.
- An error of a tool itself, such as a config that golangci-lint cannot read, is shown in full.
- A project's own jobs in `lefthook.yml` still show what they print when they fail. If the project set how lefthook
  prints, that stays.
- `CLAUDE.md` gets one or two lines: agents read most of what jig prints, and the developer the rest at a terminal. A
  message says what to do about a problem, and an agent reads nothing about what is well beyond one line.
- Facts, tried on 2026-12-28:
  - Without a terminal, golangci-lint and rumdl print no colour. lefthook 2.3.3 prints a coloured line above its
    summary, which ignores `NO_COLOR` and `colors: false`. With `output: false` in its config, also in
    `.config/jig/lefthook.yml`, a pass prints nothing, and a failure the failed job with what it said.
  - In lefthook, a file overrides the one that extends it. So jig's file leaves out `output` or `colors` where the
    project's own sets it.
  - `golangci-lint run --show-stats=false` prints nothing where it finds nothing.
  - golangci-lint now runs with `--allow-parallel-runners`, so its runs do not wait for each other.
- Change nothing in kiln's own checkout. Do not release jig, which its coordinator does.
- Ask before you change anything else. File what else you find wrong with `/kiln:bug`.
