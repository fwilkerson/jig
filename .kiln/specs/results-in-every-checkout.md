# A test result counts in every checkout

`go tool jig test` is there so that a gate takes the results of the session before it. Go refuses to do that for a
package whose tests open a file of their own checkout: it goes by the file's absolute path and time, which differ in
each. Then the whole package runs again in each other checkout, and nobody is told. In kiln, one such test cost about 33
seconds in nearly each gate for a day. In a project with 59 packages, two worktrees at one commit that run the tests in
turn run 33 packages again each time, in about 41 seconds.

Package `capture` opens its files that way, so today it ties each package that uses it to one checkout. In jig itself, 4
of the 8 packages with tests run again in a new clone. `internal/setup` does so through `capture` alone. The main
package and `capture` itself have tests that open files of the checkout, and `internal/order` has one that changes its
working directory, which ties a result too.

## Goals

- `capture` ties no result to a checkout. A project gets that with its upgrade of jig, and changes no code.
- A capture that is not what its test shows is still written anew by the next run, in whichever checkout.
- jig's own main package, whose tests take most of the gate's time, gives a result that counts in every checkout.
- `jig test` and `jig check` tell of each other package that Go will run again elsewhere, where that costs more than a
  second: its name, what ties it, and what to do.
- What they say to do works for the tie that they name. A file that the package can embed: embed it. A test that changes
  its working directory: pass the directory to the code instead. Anything else, such as a file above the package: move
  those tests to a small package of their own, so that the rest counts everywhere.

## Non-goals

- That jig frees tests which open files by themselves. Their author embeds the file, as the README says.
- What a test's child processes open. Go does not see that either.
- A check that fails or stops a commit over this, and a list of exceptions for one.

## Acceptance tests

1. **In jig:** run `go tool jig test ./...` in a clone until nothing runs any more, then once in a new clone of the same
   commit. The main package and `internal/setup` come from the cache there.
2. **In a project:** a project that jig v0.8.0 set up has two packages whose tests use `capture`. In one, a dozen
   subtests run in parallel, and each saves a capture. Upgrade jig, commit, and test it in two new clones in turn, three
   times each. Once the first has passed with nothing left to run, no clone runs a test, and no code of the project
   changed.
3. **A stale capture:** change one by hand, delete one, put an old one back with git, and commit a new text without its
   capture, then test a new clone of that. Each time, the next `go tool jig test` writes the right capture, though the
   same code already passed with it before, here and in another clone. Try each also in a package whose tests go on for
   3 seconds after the capture is written: Go keeps no result where an opened file is under 2 seconds old, which hides a
   fault in a fast one.
4. **Only what changed:** after a change to a capture of one package, the tests of the other packages with captures do
   not run again.
5. **Without jig:** `go test ./...` writes the captures as it does today.
6. **A tied package:** its tests take 2 seconds, and one reads `testdata/order.json` by its path. `go tool jig test`,
   the same with the package's name, and `go tool jig check` pass, exit 0, and name the package, that file and the way
   out. Do the same with a test that calls `t.Chdir` and with one that reads a file above its package. For each of the
   three, do what the line says: a new clone then takes the package, or the rest of it, from the cache. A package whose
   tests take a tenth of a second is tied the same way, and is not named. Neither is one that Go took from the cache in
   this run, nor one that uses `capture` alone.
7. **The gate:** `mise run check` keeps to its limit in CLAUDE.md. On a quiet machine it took 4.2 to 4.5 seconds after a
   change to one package. Where nothing changed, `jig check` still adds at most 1 second to `go test`.

## Constraints

- **Decision:** jig only tells of a tied package, and fails nothing. The developer calls that a fine starting point: a
  tie costs time and never gives a wrong result, and some files cannot be embedded, so a failure would need exceptions.
- **A stale capture that passes is worse than a slow gate.** A run that writes a capture had the old one at its start.
  If its result counted for the old one, the next run would leave an old capture in place, and a commit without the new
  one would pass in the gate.
- **It was tried.** A variable for each package with the hash of its captures, which `jig test` sets and `capture`
  reads, while it reads the file itself past package `os`, held in jig for tests 1 (`internal/setup`), 2 and 3. Go keys
  a result by each variable that a test reads. Another design is as good if it holds too.
- **A path from the working directory is not enough.** Go keeps one list for each test binary, that of its last run in
  any checkout, and goes by its order too. With such a path in `capture`, 13 or 14 of the 33 packages above still ran
  again.
- **What a test opened is known without another run.** `GODEBUG=gocachetest=1` has `go test` print an ID for each
  package, under which Go keeps the list of what the test opened, in `GOCACHE`. `go help cache` documents the variable,
  and nothing documents the list. So if a later Go keeps it otherwise, jig says nothing of tied packages, and all else
  works. `go test -exec` is no way there, since Go then keeps no result at all. The tests see this variable too, so a
  value that the project sets for it stays in it.
- **A test that needs the whole checkout stays tied.** `TestFetch` in `jig_test.go` walks all of it, and has to run
  again when a file there changes. It may move to a small package of its own. Only `capture` reads past package `os`,
  since a result would else pass where a file that it depends on has changed.
- What `jig test` prints with arguments is what `go test` prints, since another program may read it. What jig adds goes
  to stderr.
- An agent reads what jig prints, so it takes one line for each tied package, and none where there is no such package.
- The README and the docs of the packages say today that `capture` ties a result, and which variables a test sees. Bring
  both up to date.
- Do not push or release: the coordinator does. This needs no paid sessions beyond your own and its reviews.
- Ask before you change anything else, and file what else you find wrong with `/kiln:bug`.
