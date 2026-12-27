# jig

A style command and test helpers that hold Go projects to rules no other tool checks. [README.md](README.md) shows each,
and `go doc -all` on a package is its contract. Read the doc of each package you touch before you change it.

Other modules require this one. A change to an exported name, a flag or an output reaches them at their next upgrade.

Where the session has an `LSP` tool, prefer it to text search for a definition, references or implementations in Go
code.
