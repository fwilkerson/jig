# A release can have files

`jig release` creates a GitHub release without files. A project that ships a program, such as kiln with its archives for
two Macs, needs them there, and at the moment that the release becomes public: its install line downloads from
`releases/latest/download/`.

## Goals

- A project says how to build the files of its release in one mise task, `build-release`, beside `try-release`. jig runs
  it as `mise run build-release <version> <folder>`, with the absolute path of an empty folder. What the task leaves in
  that folder goes on the release.
- Nobody ever sees the release without its files, and `try-release` can download them at once.
- A version is not used up by a build that fails: the task runs once the tag is in the clone and before it is pushed.
  A tag that jig has just made goes away again, as it does today when the push fails, so a commit can fix the cause.
- A project without the task gets what it gets today, and reads nothing new.

## Acceptance tests

1. In a project whose task writes two files, the release has both, and the last line says so, as in `jig: v0.5.0 is out
   with 2 files, and try-release passed. See …`.
2. The checkout has a file that git does not track and one that it ignores. The task sees neither, and a Go program that
   it builds with `go build` says in `go version -m` that it is `v0.5.0`, not `v0.5.0+dirty`.
3. The task fails. jig exits with 1 and shows what the task printed. No tag is left in the clone, and no tag or release
   is on the remote. After a commit that fixes the task, the same command releases the same version.
4. The task leaves the folder empty, or puts a folder in it. jig stops as in test 3, and says what is wrong.
5. gh fails once the tag is out. The same command then builds the files again from the tag, and creates the release with
   them.
6. A draft of the version is on GitHub, as gh leaves one when someone ends it while it uploads. jig stops before its
   first step, and names the command that deletes the draft.
7. The release is out already. The same command builds nothing, and only runs `try-release`.
8. After each run, also one that someone ended, nothing that jig made for the build is left: no folder, and no worktree
   in `git worktree list`.

## Constraints

- **Decision:** the files are built on the developer's machine, not in a workflow. A workflow is slower and fails more
  often, and with immutable releases it could not add files later. `go doc` and the README say so, and that a workflow
  that creates the release or builds its files has to go.
- **Decision:** the build runs in a clean checkout of the tag, and not in the developer's. Go stamps `+dirty` on a
  program as soon as one file there is untracked, tried on Go 1.27.2. In a linked worktree and in a clone it stamps the
  tag.
- **Fact:** `gh release create` with files makes a draft, uploads them, and publishes it last (gh 2.108.0, `gh release
  create --help`).
- mise may ask whether to trust a config in a new place. The one in the clean checkout is the one of the commit that the
  developer releases, so jig may tell mise to trust it, for that run alone.
- What `go doc` says of `jig release` stays true: it keeps no state, and never moves or deletes a tag or a release that
  is out. A draft is the developer's to delete.
- The build of this task pushes nothing, and creates nothing on GitHub. jig itself gets no `build-release`, since Go
  fetches it as source. Its proof on GitHub is kiln's next release.
- `mise run check` keeps to its limit in CLAUDE.md. Other sessions keep the machine busy, so compare with main in turns.
- Ask before you change anything else, and file what else you find wrong with `/kiln:bug`.
