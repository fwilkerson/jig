# quiet-check: print for agents, and run the checks at once

## Goals

- What `jig check` and jig's commit hook print is written for an agent, since agents and kiln run them far more often
  than the developer does. A run that passed costs next to nothing to read, and a failure shows what to fix, and no
  more.
- `jig check` takes less time in every project, because its checks run at the same time.
- Each session that works on jig knows whom jig prints for, before it adds a message.

## Acceptance tests

### 1. A pass

- **Given**: jig, and a scratch clone of kiln, where all checks pass.
- **When**: someone runs `jig check`.
- **Then**: it prints one short line that says so, and exits with 0. Today it prints 26 lines in kiln.

### 2. A failure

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

### 4. Time

- **Given**: a machine as quiet as it gets, with jig from before this work and after it run in turns.
- **When**: `jig check` runs five times each in jig and in the clone of kiln, with nothing changed, and five times in
  jig after a change to `internal/setup`.
- **Then**: the report shows all medians. With nothing changed, about 0.4 seconds less is expected, and no case is
  slower.

### 5. An end from outside

- **Given**: a `jig check` at work, with its tests still running.
- **When**: someone presses ctrl+c, or kiln ends it.
- **Then**: no process that it started stays behind.

## Constraints

- **One output for everyone.** jig has no flag for agents and does not look at `AI_AGENT`, `CLAUDECODE` or `NO_COLOR`.
  Two outputs would each need tests, and the developer could not see what an agent saw. The developer prefers output for
  agents, and accepts that colours go.
- `jig test` prints what `go test` prints, as today. Someone who runs it wants to see the tests, and their times.
- Exit codes, commands and flags stay as they are. kiln shows what a failed gate printed to the session that has to fix
  it, so a failure must be clear without the rest.
- An error of a tool itself, such as a config that golangci-lint cannot read, is shown in full.
- A project's own jobs in `lefthook.yml` still show what they print when they fail. If the project set how lefthook
  prints, that stays.
- `CLAUDE.md` gets one or two lines: agents read most of what jig prints, so a message says what to do about a problem,
  and nothing says that all is well more than once.
- Facts, tried on 2026-12-28:
  - Without a terminal, golangci-lint and rumdl print no colour. lefthook 2.3.3 prints a coloured rule and about 230
    bytes for each commit that passes, and `NO_COLOR=1` does not change that. With
    `LEFTHOOK_OUTPUT=failure,execution_out`, a pass printed one empty line, and a failure what the hook found.
  - `golangci-lint run --show-stats=false` prints nothing where it finds nothing.
  - golangci-lint now runs with `--allow-parallel-runners`, so its runs do not wait for each other.
- Change nothing in kiln's own checkout. Do not release jig, which its coordinator does.
- Ask before you change anything else. File what else you find wrong with `/kiln:bug`.
