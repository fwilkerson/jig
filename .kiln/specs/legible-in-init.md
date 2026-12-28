# jig init brings /legible to each project

`/legible` looks at changed Go code for names, comments and small functions that make a reader stop. It lives in jig's
own `.claude/skills/legible/SKILL.md`, and kiln has a copy made by hand. In jig and kiln it found about 170 places, and
sessions fixed all but one. So the developer wants it in each project that uses jig.

## Goals

- After `jig init`, a project has the skill, and an upgrade of jig brings its new text, as with the other files that
  jig owns.
- There is one text. What jig's repository runs on itself is what `jig init` writes elsewhere, and the gate fails if the
  two could differ.
- The README and `go doc` say what the skill does, what a look costs, and how a project has it run: a sentence in
  `CLAUDE.md`, for which jig's own is the model. It is no part of `jig check`, which starts no model.

## Acceptance tests

1. In a new project with Go code and two commits, `jig init` writes the skill. A session of Claude Code there runs
   `/legible HEAD~1..HEAD`, and gets an answer about that range.
2. A second `jig init` changes nothing. After an upgrade whose skill has another text, `jig init` writes that one.
3. A project has a skill `legible` that jig did not write. `jig init` leaves it alone, and says in one line that it did
   and how to get jig's.
4. git ignores `.claude/` in a project. `jig init` says how to commit the skill all the same.
5. A project without `.claude/` that nobody uses Claude Code in gets one more file and no other change. `jig check`,
   `jig fix` and the commit hook do as before, also with `rumdl` on the skill's Markdown.

## Constraints

- **Decision:** each project gets it, without a flag to leave it out.
- **Decision:** `jig init` changes no `CLAUDE.md`. What a project asks of its sessions is its own.
- **The text of the skill stays as it is, word for word.** Only the developer changes it, and a trial of a new line and
  another effort is under way. A comment that tells jig's file from another, as for test 3, may go in its front matter,
  as long as Claude Code still reads the skill. Make it easy to put another text or effort in later.
- kiln's copy is the same text without that comment. It is fine if kiln has to delete it once before `jig init`.
- Paid sessions for the tests cost at most $5 in all.
- `mise run check` keeps to its limit in CLAUDE.md. Other sessions keep the machine busy, so compare with main in turns.
- `kiln` and `odh` are other repositories. Read them, and change nothing there.
- Ask before you change anything else, and file what else you find wrong with `/kiln:bug`.
