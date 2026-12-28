# gate-time: keep jig's gate, and what jig adds to other gates, fast

## Goals

- jig's own gate takes at most 5 seconds after a change to any package, on the developer's machine while it is quiet.
  Today it takes 8 to 9. Agents run it again and again, so its time decides how fast they get work done.
- `jig check` takes at most 1 second in a project where nothing changed since the last run. Each project that uses jig
  pays that on every gate. In jig itself it is 0.9 seconds today.
- Each session that works on jig knows both limits before it adds a test or a check.
- The gate gives the same answer on a busy machine, only later.

## Acceptance tests

### 1. After a change

- **Given**: a quiet machine, and a change to a file of `internal/setup`, which the slow tests depend on.
- **When**: someone runs `mise run check` five times, with another such change before each.
- **Then**: the median is at most 5 seconds. The report shows the five times, and five from before this work.

### 2. With nothing changed

- **Given**: jig, and a scratch clone of kiln with this jig, each after a run that passed.
- **When**: someone runs `jig check` five times there.
- **Then**: the median is at most 1 second in jig, and the report shows it for both, with what takes the time in kiln.

### 3. A busy machine

- **Given**: other work that keeps all cores at work, and a second gate that runs at the same time in another worktree.
- **When**: jig's tests run 20 times without a cache.
- **Then**: all runs pass, and each capture in `testdata/shown` stays as it is.

### 4. The tests still catch what they caught

- **Given**: a break in each thing that a slow test of the root package holds, one at a time.
- **When**: the tests run.
- **Then**: the test that failed before for that break fails now too.

## Constraints

- **The limits go in `CLAUDE.md`**, in a few lines: both numbers, why they matter, that a median of several runs on a
  quiet machine counts, and that a test or a check has to be worth its time.
- **The gate never fails for its time.** A busy machine would then stop good work.
- **No test goes only because it is slow.** One that another test makes needless may go, and the report names it.
- No sleeps, and no longer waits to hide a race.
- Facts, from 2026-12-28 on this machine with 18 cores:
  - Without the root package's tests, all of `jig check` takes about 1 second. Those tests take 7 to 9.5, one after the
    other, and none calls `t.Parallel`. In one run, `TestCommit` took 5.0, `TestPassedTestsDoNotRunAgain` 1.3 and
    `TestInit` 1.3. The longest subtest took 1.2.
  - `newRepo` calls `t.Setenv`, which Go refuses in a parallel test. The subtests of `TestCommit` share one repository.
  - jig runs golangci-lint with `--allow-serial-runners`, so its runs wait for each other, in tests and between
    projects. See whether `--allow-parallel-runners` is safe with the cache that they share. GoLand's plugin runs it so.
    If it is, gates of different projects no longer wait for each other either.
- What jig prints, its commands and its flags stay as they are.
- If 5 seconds cannot be reached without giving up what a test catches, stop at what can, and say what it would take.
- Change nothing in kiln's own checkout. Do not release jig, which its coordinator does.
- Ask before you change anything else. File what else you find wrong with `/kiln:bug`.
