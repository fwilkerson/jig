# legible-pass: look once at all of jig's code, and fix what makes a reader stop

## Goals

- Each package of jig has had one look by `/legible`, and what it raised is fixed, or left for a stated reason. Most of
  this code is older than `/legible`, agents wrote it, and the developer wants to read it without stopping.
- The developer learns what such a look brings in settled code: what it raised, what became of it, and why.
- jig does all that it did before.

## Acceptance tests

### 1. Each package had its look

- **Given**: the packages `.`, `capture`, `internal/once`, `internal/order`, `internal/prose`, `internal/setup` and
  `internal/typed`.
- **When**: the work is ready.
- **Then**: `/legible` ran once on each, with its directory. The report lists each find by package, and says whether it
  was fixed or why it was left.

### 2. Nothing changed for a user

- **Given**: the code before and after.
- **When**: someone runs `jig check` and compares `testdata/shown`, `jig`'s usage and `go doc -all ./capture`.
- **Then**: the check passes. The captures and the usage are the same, and so is each exported name and signature in
  `capture`.

## Constraints

- **The developer has chosen already.** After a look at a package, `/legible` says to change nothing until the developer
  picks. They asked for the fixes with this page, so do not wait for them.
- **A find is an opinion.** Leave one that is wrong, or whose fix would read only differently and not better, and say
  so. Code that reads well stays as it is.
- **These looks stand in for the one that `CLAUDE.md` asks for**, so run none on the range of this work, and no second
  one on a package. `/code-review` runs as always, after the fixes.
- **One commit for each package.** jig sorts declarations, so a function with a new name moves, and a diff over all
  packages would be hard to read.
- **Other modules use `capture` and the `jig` command.** Its exported names, the commands, the flags and what they print
  stay. If a find asks for a change there, leave it and put it in the report. A comment may change.
- **The text of `/legible` stays**, in `.claude/skills/legible/`. If it raised something that it should not have, say so
  in the report.
- Ask before you change anything else. File what else you find wrong with `/kiln:bug`.
