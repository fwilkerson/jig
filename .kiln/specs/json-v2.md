# jig is on Go 1.27.5, and reads JSON with encoding/json/v2

jig is on Go 1.27.2, where `govulncheck` finds 8 vulnerabilities in Go itself. Go 1.27.5 fixes all of them. jig's code
reaches one, GO-2026-7038, through `encoding/json`. The developer wants jig on the newer Go now, and on v2 of the JSON
package with it.

## Goals

- jig needs Go 1.27.5, in `go.mod` and wherever else it names the version it needs.
- All of jig's Go code, tests included, uses `encoding/json/v2` and `encoding/json/jsontext`, and none `encoding/json`.
- jig does as before in each command. Nothing it prints changes, except for the version.

## Acceptance tests

1. `govulncheck -show verbose ./...` finds no vulnerability, neither in code that jig calls nor in what it requires.
2. `git grep '"encoding/json"' -- '*.go'` prints nothing.
3. Each place that reads JSON gets the same values as before from the real output of its command: `go list`,
   `go mod edit`, `go env`, `mise tasks ls`, `mise ls`, `mise env`, `lefthook dump`, `golangci-lint` and `gh api`. Say
   for each how you saw that. A test whose fake prints the JSON shows it only if the fake prints names as the real
   command does.
4. `jig release` still finds the task `build-release` of a project, and still stops at a release that is a draft on
   GitHub.
5. In a project on Go 1.27.2 that upgrades to this jig, `go.mod` then asks for 1.27.5, `go tool jig init` writes that
   version into `.config/mise/conf.d/jig.toml`, and `jig check` passes. Where `GOTOOLCHAIN` is `local`, the command that
   upgrades needs `GOTOOLCHAIN=auto` before it, or Go stops it. `bugs/an-upgrade-of-jig-stops-where-go-stays-local.md`
   reports that.
6. `mise run check` passes and keeps to its limit in CLAUDE.md. On 28 December it took 3.5 to 4.2 seconds after a change
   to one package.

## Constraints

- **Decision:** both changes come in this one task.
- **Decision:** projects that use jig need Go 1.27.5 from their next upgrade of jig on. The `go` line itself moves,
  since `jig init` takes a project's version of Go from there.
- **v2 matches names by their exact case, and v1 did not.** Many structs here have fields without a tag, such as `Draft`
  and `Body` for `gh`, and `Name` and `Source` for `mise`, whose output has them in lower case. In v2 such a field stays
  empty with no error. So a draft would pass for a release, and a release would leave out its files. Give each such
  field its exact name in a tag, and do not bring v1's matching back with an option.
- `go doc encoding/json` lists all differences, under "Migrating to v2". `go list -json` prints one object after
  another, and not a list, so `internal/typed` reads a stream.
- v2 builds with Go 1.27.5 as it comes. It does not with `GOEXPERIMENT=nojsonv2`, which is fine.
- `go tool jig init` rewrites jig's own config after the change of `go.mod`. `.config/mise/mise.lock` has to follow.
- `govulncheck` is on the developer's PATH, and no tool of this project. Leave it that way: a monitor of kiln is to run
  it, for which kiln has a spec of its own.
- Raise no other module or tool. Do not push or release: the coordinator does, once this landed.
- This needs no paid sessions beyond your own and its reviews.
- Ask before you change anything else, and file what else you find wrong with `/kiln:bug`.
