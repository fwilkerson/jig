# A test result counts in every checkout

`go tool jig test` is there so that a gate takes the results of the session before it. Go refuses to do that for a
package whose tests open a file of their own checkout: it goes by the file's absolute path and time, which differ in
each. Then the whole package runs again in each other checkout. In a project with 59 packages, two worktrees at one
commit that run the tests in turn run 33 packages again each time, in about 41 seconds.

Package `capture` causes most of that, since it reads and writes its files from within the test. So the test now only
reports its text, and jig writes the file. Go keeps what a test reports with its result, so jig gets the text also where
no test runs.

## Goals

- `capture` opens no file, and ties no result to a checkout. A project gets that with its upgrade of jig, and changes no
  code.
- `jig test` and `jig check` write each capture that is not what its test shows, also where Go takes the result from its
  cache.
- jig's own main package, whose tests take most of the gate's time, gives a result that counts in every checkout.
- What jig prints of the tests stays as it is.

## Non-goals

- That `go test` without jig, or a run from GoLand, writes captures. The developer gave that up for the simpler design.
- That jig tells of a package which other files tie to a checkout. A monitor of kiln is to find those at night.
- That jig deletes the capture of a test that is gone. `jig strings` names it, as today.
- That `jig check` fails over a capture. As today, it writes the right one and passes.

## Acceptance tests

1. **In jig:** run `go tool jig test ./...` in a clone until nothing runs any more, then once in a new clone of the same
   commit. The main package and `internal/setup` come from the cache there.
2. **In a project:** a project that jig v0.8.0 set up has two packages whose tests use `capture`. In one, a dozen
   subtests run in parallel, and each saves a capture. Upgrade jig, run `go tool jig test`, commit, and test it in two
   new clones in turn, three times each. No clone runs a test, and no code of the project changed.
3. **A wrong capture:** change one by hand, delete one, put an old one back with git, and commit a new text without its
   capture, then test a new clone of that. Each time, the next `go tool jig test` writes the right capture and runs no
   test. So does `go tool jig check`.
4. **Which captures a run writes:** `go tool jig test -run TestCart ./cart` writes those of `TestCart`, and leaves the
   others as they are. A test that fails, or that saved nothing, leaves its capture alone too, and the tests beside it
   still write theirs.
5. **A long capture:** one of 100 KB, with lines of 10 KB, is the same byte for byte as the one that v0.8.0 writes,
   apart from its first line. So is one with colour codes, and that of a run with `-count=2`. What a program prints that
   a test starts never becomes a capture of that test, such as the test binary itself or a nested `go test`.
6. **What jig prints:** `go tool jig test` with arguments prints what `go test` does with the same ones, apart from the
   times, the order of the packages, and the escape character of a colour, which `go test -json` drops. See that for a
   pass, a failure in one of several subtests that run in parallel, a skipped test, a panic, a test that calls
   `os.Exit`, a timeout, code that does not build, a package without tests, and an example that fails. See it also with
   `-v`, `-json`, `-run` that matches nothing, `-bench`, `-cover`, `-list` and `-c`. `jig check`, and `jig test` without
   arguments, print what they do today.
7. **One result for both:** after `go tool jig test ./store` has passed, `jig check` does not run the tests of `store`
   again.
8. **The gate:** `mise run check` keeps to its limit in CLAUDE.md. On a quiet machine it took 4.2 to 4.5 seconds after a
   change to one package. Where nothing changed, `jig check` still adds at most 1 second to `go test`.

## Constraints

- **Decision:** this design took the place of one in which `capture` read its file behind Go's back, a variable held the
  hash of the captures, and jig read Go's debug output. The developer wants no such tricks. If this one needs one, stop
  and ask.
- **Decision:** `capture` prints its text to stdout as encoded lines, where a variable that jig sets is there, and jig
  takes them out. `jig test` and `jig check` both run `go test -json -v=false`, whose events hold the plain output of
  `go test`, from the cache too. With `t.Attr`, tests have to run as with `-v`, and the events then lack some of that
  output, such as the exit status of a test that calls `os.Exit`. The developer chose this when asked.
- Go keeps results with `-json` apart from those without it. So each run of jig has to use it.
- jig writes captures only in the packages of the project's own module, whatever package the arguments name. A run that
  names files, such as `jig test cart_test.go`, writes none, since Go has one name for the package of each such run.
- **A test that needs the whole checkout stays tied**, such as `TestFetch`, which has to run again when any file there
  changes.
- The first line of each capture says that `go test` writes the file, which is no longer true. Have it name
  `go tool jig test`. Each project then gets that change in all its captures with its first run after the upgrade.
- The README and the docs of the packages say today that `capture` ties a result, and that `go test` writes the file.
  Bring both up to date.
- Do not push or release: the coordinator does. This needs no paid sessions beyond your own and its reviews.
- Ask before you change anything else, and file what else you find wrong with `/kiln:bug`.
