# An upgrade of jig that needs a newer Go stops for a developer whose GOTOOLCHAIN is local

The README says that the command that set a project up also upgrades jig, and moves `go.mod` to the new version. Where
`GOTOOLCHAIN` is `local`, as in the shell of jig's own developer, that fails each time a jig needs a newer Go than the
project has. mise gives the project's directory the Go that `.config/mise/conf.d/jig.toml` names, only `jig init`
raises that, and the old Go cannot run the new jig. Go's message does not say what to do.

## How it was seen

In a project that jig v0.7.0 had set up on Go 1.27.2, with `GOTOOLCHAIN=local`, mise's shims on `PATH` and Go 1.27.5
installed in mise too. A module proxy on disk had the jig that needs Go 1.27.5 as v0.8.0:

```text
$ go run github.com/fwilkerson/jig@v0.8.0 init
go: github.com/fwilkerson/jig@v0.8.0: github.com/fwilkerson/jig@v0.8.0 requires go >= 1.27.5 (running go 1.27.2; GOTOOLCHAIN=local)
```

The other way that the README names stops too, where something else raised the version of jig and of Go in `go.mod`:

```text
$ go tool jig init
go: go.mod requires go >= 1.27.5 (running go 1.27.2; GOTOOLCHAIN=local)
```

With `GOTOOLCHAIN=auto` before it, each of the two commands passed, and `go tool jig check` after it, without that.

## What should happen

Who follows the README on such a machine gets the project onto the new jig, or reads there what to run instead.
