# jig

A command that sets up Go projects and holds them to one standard, and a package that saves what programs show.
[README.md](README.md) shows each, and `go doc -all` on a package is its contract. Read the doc of each package you
touch before you change it.

Other modules require this one. A change to an exported name, a flag or an output reaches them at their next upgrade.

Where the session has an `LSP` tool, prefer it to text search for a definition, references or implementations in Go
code.

When you changed Go code outside of tests, commit, and run the skill `legible` once with the range of your work, such as
`main...HEAD`. Do so before `/code-review`, so that this one sees your fixes. List in your report each thing that it
raised, and whether you fixed it or why not.

The session that coordinates the work with the developer reads [docs/coordinating.md](docs/coordinating.md) first.
