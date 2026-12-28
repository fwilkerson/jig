# release-command: one command from main to a release that was tried

## Goals

- `jig release` takes a project from main to a release that is out and tried. Today a coordinator does it by hand, from
  a list in `docs/coordinating.md`, and each project has a list of its own.
- Whoever runs it learns in one line where it stopped and why. Running it again goes on from there.
- Every project that jig sets up releases the same way, whoever runs it.

## Acceptance tests

Each runs against a repository of its own, with a bare repository as its remote and a `gh` that the test controls.

### 1. A release

- **Given**: a project on main, with commits that are not pushed, and a file with notes.
- **When**: someone runs `jig release v0.5.0 notes.md`.
- **Then**: main is pushed, and CI of that commit passes before anything else happens. The annotated tag v0.5.0 holds
  the notes and is pushed, the release on GitHub holds the same notes, and the project's task that tries a release ran
  with v0.5.0.
- **And**: an agent reads one line that names the version and where the release is. A person at a terminal gets a line
  for each step as it ends, as in `jig check`.

### 2. It stops, and goes on

- **Given**: a run that stopped at each of these: CI failed, the push of the tag was refused by a hook, `gh` failed, the
  try failed, and someone ended the command while CI ran.
- **When**: someone puts right what was wrong, and runs the same command again.
- **Then**: the first run said which step failed, why, and what to do. The second does only what is left.
- **And**: this also holds where a commit puts it right. So if the push of the tag fails, the command deletes the tag
  that it just made in the clone, and which nobody else has seen. The next run tags the new commit.

### 3. What it refuses

- **Given**: another branch than main, a change to a tracked file that is not committed, a main that lacks commits of
  the remote, a version that is not `vX.Y.Z` or not above the last, a major version that go.mod does not name, a tag of
  that name on another commit, and notes that are missing or empty.
- **When**: someone runs the command.
- **Then**: it says what is wrong, and has pushed, tagged and published nothing.

### 4. A release that does not work

- **Given**: a release that is out, and a try that fails.
- **When**: the command ends.
- **Then**: it exits with 1, shows what the try printed, and says that the version is out and needs a next one. It never
  moves or deletes a tag or a release that is out.

## Constraints

- **It keeps no state of its own.** It looks at what exists, on the remote and on GitHub, and does what is missing.
- **It runs on the developer's machine, not in GitHub Actions.** kiln tries its journeys in a hook on the push of the
  tag, which only a push from there runs. So the hooks run, and what they print is shown if they refuse the push.
- The task of the project that tries a release is the mise task `try-release`, which gets the version. The docs say so.
  A project without one gets a release that was not tried, and the output says so.
- jig gets such a task: in a scratch project, the published version runs `jig init`, puts a file in order, and passes
  `jig check`. Write it in Go, not in shell.
- A project without a workflow for the commit has no CI to wait for, and the output says so. Tell that from a workflow
  that has not started yet.
- Installing is not part of it, nor is a choice of the version or the text of the notes. Whoever runs it decides those.
- `gh` comes from the PATH. Without it, or without a login, the command says so before it pushes anything.
- **Push nothing, and create nothing on GitHub, during this build.** Its proof on the real GitHub is jig's next release,
  which the coordinator does with it. Say in the report what that has to show.
- The output follows `jig check`: brief for an agent, and a line for each step in colour for a person at a terminal.
- `docs/coordinating.md` then names the command in place of the list. Its rule to tell kiln's coordinator stays.
- The limits on time in `CLAUDE.md` hold, so no test waits for a real clock.
- Ask before you change anything else. File what else you find wrong with `/kiln:bug`.
