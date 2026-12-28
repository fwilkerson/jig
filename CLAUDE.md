# jig

A command that sets up Go projects and holds them to one standard, and a package that saves what programs show.
[README.md](README.md) shows each, and `go doc -all` on a package is its contract. Read the doc of each package you
touch before you change it.

Other modules require this one. A change to an exported name, a flag or an output reaches them at their next upgrade.

Agents read most of what jig prints, and the developer the rest, at a terminal. So a message says what to do about a
problem, and an agent reads no more than one line about what is well.

Where the session has an `LSP` tool, prefer it to text search for a definition, references or implementations in Go
code.

The gate, `mise run check`, takes at most 5 seconds after a change to any package. Where nothing changed, `jig check`
adds at most 1 to what `go test` takes in a project. Agents run both again and again, and each project that uses jig
pays for the second, so their time decides how fast work gets done. Go by the median of several runs on a quiet machine.
The gate itself never fails for its time. A test or a check has to be worth its time, so measure before you add one.

Run tests with `go tool jig test`, which takes what `go test` takes. The gate then does not run what passed again. A
test keeps its state to itself, so that it can run alone and beside others.

When you changed Go code outside of tests, commit, and run the skill `legible` once with the range of your work, such as
`main...HEAD`. Do so before `/code-review`, so that this one sees your fixes. List in your report each thing that it
raised, and whether you fixed it or why not.
