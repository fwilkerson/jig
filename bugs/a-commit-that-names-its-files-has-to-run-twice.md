# A commit that names its files stops each time jig fixes one of them, and has to be run again

Where `jig hook` fixes a staged file, a plain `git commit` takes the fix along and passes. `git commit -- <file>` stops
instead, with nothing wrong that the author could fix. They run the same command again, and it passes. For an agent that
is one more turn over its whole context, for a line that was wrapped at another word.

Agents commit this way often: a session that shares a checkout with others names its files, so that the commit takes
nothing that someone else staged. Bug reports, specs and notes are all committed so, and they are Markdown, where a
paragraph is rarely wrapped just as rumdl does it.

## How it was seen

In a new clone of commit 3aeca76, after `mise exec -- lefthook install`, with git 2.56.0:

```sh
printf '# A\n\n%s\n' 'This paragraph has one line that is longer than the hundred and twenty columns at which rumdl wraps the text of each paragraph here.' >a.md
git add a.md
git commit -m 'docs: add a' -- a.md
```

It ends with exit status 1, and no commit:

```text
│ jig › exit status 1
  jig fixed a.md. Run the same git commit again.
```

Without `-- a.md`, the same commit passes, and holds the paragraph wrapped. `Hook` in `internal/setup/hook.go` stops
where the name of git's index begins with `next-index-`, since a fix that is added there gets into the commit, but not
into the index that git keeps.

## What should happen

The commit passes the first time, and holds the fix, as one without names does. Afterwards `git status` shows nothing
for the files that it named. What else was staged or changed stays as it was, and is not in the commit. Where the commit
fails after the fix, such as at a later job or an empty message, nothing is staged that was not before.

A fix that jig cannot make by itself, or one in a file with changes that are not staged, stops the commit as today.
