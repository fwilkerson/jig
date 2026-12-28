# A commit stops at a Go comment a few columns too long, and its author has to wrap it by hand

jig wraps a long paragraph in Markdown by itself, and the commit goes on. For a long line in a Go comment it stops, and
no tool of jig's can wrap that. Agents write to the limit of 120 columns as well as they can, but cannot count columns.

In kiln and jig, since kiln has jig, 54 of 342 commits stopped at a line that was too long, in 26 of 55 sessions. That
cost some 55 to 60 turns, each over the whole context of a session. Of the 125 lines, 100 were comments, and 110 were 1
to 3 columns over. In 10 cases the commit stopped once more, since the author had wrapped by hand and missed again. One
comment went from 123 columns to 121, and then to 122.

A smaller case is a commit that names its files, as in `git commit -- <file>`. Where jig fixes one of them, it stops the
commit and has the author run the same command again. That was seen twice only. But it would meet each such commit whose
comments jig wraps.

## How it was seen

In a clone of commit eded7ba, after `mise exec -- lefthook install`, with this as `internal/try/try.go`:

```go
// Package try shows a comment that is too long.
package try

// Greet says hello to whoever is named, and it returns the text that it printed so that a caller can go on with it there.
// The next line of the same paragraph stands here, and is short.
func Greet(name string) string { return "hello " + name }
```

```text
$ git add internal/try && git commit -m 'feat: greet'
│ jig › exit status 1
  internal/try/try.go:4:1: The line is 122 characters long, which exceeds the maximum of 120 characters. (lll)
  // Greet says hello to whoever is named, and it returns the text that it printed so that a caller can go on with it there.
  jig: there is no commit. Fix by hand what is above, stage it, and commit again.
```

`jig fix` leaves that line as it is, too.

For the smaller case, with git 2.56.0 and a new file `a.md` whose paragraph has a line of more than 120 columns:

```text
$ git add a.md && git commit -m 'docs: add a' -- a.md
│ jig › exit status 1
  jig fixed a.md. Run the same git commit again.
```

Without `-- a.md`, that commit passes and holds the fix. `Hook` in `internal/setup/hook.go` stops where the name of
git's index begins with `next-index-`, since a fix that is added there gets into the commit, but not into the index that
git keeps.

## What should happen

**A long comment.** The commit passes, and holds the comment's paragraph wrapped at 120 columns, as it does for
Markdown. `jig fix` does the same. The paragraph is filled anew, so that no word is left alone on a line. A paragraph
with no line over 120 columns stays as its author wrapped it. An example of code in a comment, a directive such as
`//go:build` and a table stay as they are, and a list keeps its form. What `go doc` shows is the same text as before.

What cannot be wrapped that way stops the commit as today, such as a long line of code.

The formatter `golines`, which golangci-lint has, does not do this. With `shorten-comments`, it left the last word of
the line above alone on the next, broke an example of code in a comment, and spread a call over four lines for the
comment behind it.

**A commit that names its files.** It passes the first time, and holds the fix. Afterwards `git status` shows nothing
for those files. What else was staged or changed stays as it was, and is not in the commit. Where the commit fails after
the fix, such as at a later job, nothing is staged that was not before. A fix in a file with changes that are not staged
stops the commit as today.
