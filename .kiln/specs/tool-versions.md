# The versions of the tools that jig brings stand in jig's own mise.toml

jig brings `golangci-lint`, `lefthook` and `rumdl` to each project. Their versions stand in the template
`internal/setup/files/mise.toml`, where nobody looks for newer ones. kiln's monitor `deps` looks at the `mise.toml` at
the root of a repository, among others. So the developer wants the versions there, and jig takes them from there.

## Goals

- `mise.toml` at the root of jig is the one place where someone sets these three versions. The template holds none, and
  gets them as it gets the version of Go today.
- `deps` finds a newer version of each tool in jig, with no change to kiln or to the monitor.
- Nothing changes for a project that uses jig.

## Acceptance tests

1. Someone raises `rumdl` in `mise.toml` and runs `go tool jig init`. `.config/mise/conf.d/jig.toml` and the lock files
   then hold the new version, and `mise run check` passes. Without `go tool jig init`, `mise run check` fails and names
   that command. Try it with `rumdl` 0.4.3, and undo it.
2. `kiln deps` at the root of jig lists `rumdl`, for which it finds nothing today. A newer version is out: mise names
   0.4.3.
3. In a new project, and in one that jig v0.8.0 set up, `jig init` writes the same files as v0.8.0 does, byte for byte.
4. A test fails if `mise.toml` lacks one of the three tools, so that no project gets a config with a version missing.
5. `mise run check` passes, in a new clone too, and keeps to its limit in CLAUDE.md. On 28 December, its median was 4.2
   to 4.5 seconds after a change to one package, on a quiet machine.

## Constraints

- **Decision:** the versions move to `mise.toml`. A command of jig's own that lists newer versions for `deps` was turned
  down, since it would repeat what `kiln deps` does.
- `go:embed` reaches no file above its package, so `internal/setup` cannot embed the `mise.toml` at the root itself.
- Only the versions of these three tools go to projects. What else stands in jig's `mise.toml`, such as the task
  `try-release`, stays in jig.
- In jig, mise then finds each of the three in `mise.toml` and in `jig.toml`. Find out which lock file it uses for them,
  and leave the lock files so that `mise run check` changes none. kiln has a `mise.lock` at its root beside
  `.config/mise/mise.lock`.
- The comments at the top of `mise.toml` say where the tools stand. Bring them up to date.
- Raise no version in what you commit. The monitor does that once this landed. Do not push or release: the coordinator
  does.
- This needs no paid sessions beyond your own and its reviews.
- Ask before you change anything else, and file what else you find wrong with `/kiln:bug`.
