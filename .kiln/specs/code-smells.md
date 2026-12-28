# code-smells: a second look with the developer's taste

## Overview

jig fixes what has one right answer. What is left takes taste: whether a function is worth the hop, whether a name tells
what is behind it, and whether a comment helps. A rule cannot settle these. A complexity score tried to, and agents bent
code to please it. The developer now finds such places only by reading.

This spec gives that reading to an agent that knows the developer's taste, which is close to John Ousterhout's in *A
Philosophy of Software Design*. It is a skill, `/legible`, that a job runs before `/code-review` and whose finds it then
fixes. It begins in jig alone. What it raises and costs in jig's next jobs shows whether other projects should have it.

## Goals

- A change that is hard to read for no reason is caught while it is new, and the developer need not find it.
- What the agent raises is what the developer would have raised, and it leaves alone what they find fine.
- The developer's taste is in one short text, which they can read and change.
- The developer sees from the report of each job what was raised, and what became of it.
- A job pays about $0.90 and two and a half minutes for it, with the fixes. That is as much as `/code-review`.

## Non-goals

- Other projects, for now. `jig init` does not write the skill, and no kiln setting names it. Both are for a later spec,
  once the developer is content with what it raises in jig.
- A score, a limit, or anything that fails `jig check` or a commit.
- The shape of a project across its packages, and bugs. The wording of messages, which `jig strings` lists.
- Languages other than Go.
- Code that no job touches. It stays as it is until a job changes it, or the developer asks for a look at it.

## Acceptance tests

Tests 1 to 4 run the skill on real commits, each three times, and hold where at least two runs do what they say. Try
them in a clone, and change nothing in kiln's own checkout.

### 1. A function that is not worth the hop

- **Given**: kiln at `79f192d`, a refactoring that made a method `tookBack` of one condition in a `switch`.
- **When**: a session runs `/legible 79f192d~1..79f192d`.
- **Then**: the agent asks to have the condition written in its case again. It does not ask
  for that with the methods that change a job, since the head of `rules.go` says that such changes go through them.

### 2. The example that started it

- **Given**: a change that adds `internal/prose/unshown.go` as it is in jig at `c58dad8`, where `findShownVars`,
  `addShownVars`, `addParam` and `addField` are one loop in four functions.
- **When**: a session runs `/legible` on it.
- **Then**: jig's list names the four, and the agent asks to have at least `addField` written in place.

### 3. Functions that are worth it

- **Given**: the same change, which also adds `hasLetter` and `literal`, each with one caller.
- **When**: a session runs `/legible` on it.
- **Then**: the agent asks for neither of them to be written in place.

### 4. Names and comments

- **Given**: kiln's commits `8b6880a`, `3b3fc6a`, `0c025d4` and `b404672`, and the 15 points under Facts.
- **When**: a session runs `/legible` on each.
- **Then**: it raises at least 8 of the 15 over the four, and on each commit at most 3 places beyond them.

### 5. A job in jig

- **Given**: a job in jig that changes Go code outside of tests, such as the build of this spec once the skill works.
- **When**: the job goes on to land.
- **Then**: `/legible` ran before `/code-review`. The job's report lists each find, and whether the session fixed it or
  why it did not.

### 6. A change without Go

- **Given**: a change of Markdown and tests only.
- **When**: a session runs `/legible` on it.
- **Then**: it says that there is nothing to look at, and reads nothing else.

### 7. What kiln passes

- **Given**: the range of a job, followed by a comma and a sentence, as kiln writes it for the build of a spec:
  `<base>...HEAD, which builds the spec <file>: ...`
- **When**: a session runs `/legible` with all of that.
- **Then**: it looks at the range, and the rest does not stop it.

### 8. A look by hand

- **Given**: a package of old code.
- **When**: the developer runs `/legible` with the package in place of a range.
- **Then**: they see what the agent raises there, and nothing changes until they say what to fix.

### 9. Nothing fails

- **Given**: a project with functions that the list names.
- **When**: the developer runs `jig check`, or commits.
- **Then**: both pass, and neither says a word about them.

## Constraints

### The text

The skill takes these words as they are. What stands around them, such as how it gets the diff and the list, is the
builder's. A change to the text is tried on tests 1 to 4 first, side by side with this one.

```markdown
You read Go code for the developer who owns it. Agents wrote most of it, so the developer often meets a function for
the first time where it is called. Raise what would make them stop there and wonder.

- **A name** says at the call what the function does or gives back, to a reader who knows Go and has not seen the
  body. `brief(m.Every)` formats a time span, `named(spec)` returns what is wrong with a name, and
  `without(ctx, tree, file, why)` deletes a file and commits that. Nobody would guess any of these, and a good comment
  does not make up for such a name. A few words are enough, since the receiver, the arguments and what takes the
  result tell their part. A name that is a whole sentence is as hard to read, and what it says belongs in the
  comment.
- **A comment** has done its work where a reader who hovers over the call then knows what the function is for. It
  need not tell all that the function does. It does not help where it repeats the name, where it takes another
  function to understand it ("compare is lacking, as git tells it now"), or where it puts a plain thing in odd words
  ("commits the end of a file", for one that deletes it).
- **The project's own words** are fine where its README or package doc explains them. A comment need not do so
  again.
- **A private function with one caller** has to be worth the hop. Alone, almost each looks fine, so compare the
  caller as it is with the caller as it would be with the code written in place, and a comment there if it needs
  one. Raise the function if the second reads better, as it often does for a condition, an assignment, or a few
  lines that do what their name says. That it pairs with another function is no reason to keep it. A function is
  worth the hop where its name tells what happens, and the code would distract from what the caller is about, such as
  the parsing of a string or a long computation. Length is no fault, neither in the function nor in the caller.
- **A method that changes the state of its own type** is normal. Raise it where it reads as a mere question, and
  neither its name nor its comment says that it changes something. Where its file states a rule that such changes go
  through methods, keep the method.

Most code is fine, and to find nothing is a good answer. Leave alone what you are not sure of.
```

### Decisions

- **What the developer holds**: a function is fine if someone can read it once and understand all it does. Splitting is
  good where a well-named function holds a capability, so that a reader opens it only for that. Length and complexity
  are no smells by themselves, nor is the distance from the caller.
- **A function with one caller is compared with the same code written in place.** Judged alone, almost each looks fine,
  to an agent and to a developer who has read ten of them.
- **A command of jig's lists the private functions with one caller** that the change adds or touches, without a model,
  and the skill puts that list in the prompt. The list is where to look, and never a finding. It is `jig once`,
  which takes a range or a directory.
- **It is a skill that runs in a subagent of its own**, so that the one who judges did not write the code. The skill is
  in jig's repository, with `context: fork`, `background: false` and `effort: medium`. It takes the session's model.
- **The subagent changes nothing.** Its answer asks the session to fix each find or leave it with a reason, and to list
  all of them in its report. In the trial, sessions fixed all 10 finds and refused none, so a wrong find becomes code.
  The developer reads these lists in the first jobs. If finds were fixed there that should not have been, the text is at
  fault.
- **A line in jig's `CLAUDE.md` starts it**: a session that changed Go code outside of tests runs `/legible` once,
  before `/code-review`, so that this one sees its fixes. The skill's description says to run it only where the
  developer or the project's instructions ask.
- **It is no part of the gate**, which has to give the same answer for the same code. `jig check` starts no model.
- **It looks only at what the change touched**, unless it is given a package.
- **Later, kiln enforces that it ran**, and not what the session did with it. kiln's coordinator would build a list of
  reviews for that, if the first jobs show that it is worth it.
- **The examples come from code that is public**, such as kiln, practices and jig itself, since jig is public.

### Facts

- The developer judged 23 functions before this, and the text comes from what they said. 16 are fine, 4 on the fence and
  3 not. Of 10 names that they read at the call, 8 are not fine and 2 on the fence.
- What a review of four commits of kiln raised, of the 15 points below:

  | Where the text is                             | Raised   | Cost of a run  | Seconds    |
  |-----------------------------------------------|----------|----------------|------------|
  | Rules in `CLAUDE.md`, with one `/code-review` | 0 of 4   | $0.98 to $1.06 | 143 to 145 |
  | `REVIEW.md`, with one `/code-review`          | 6 of 15  | $0.79 to $1.07 | 141 to 158 |
  | A skill of its own, beside `/code-review`     | 10 of 15 | $0.14 to $0.22 | 16 to 27   |

  All on Opus 5.6 at effort medium. The rules ran on one commit. `REVIEW.md` ran once on each, and once more on
  `b404672`, where it raised none of the 4. It raised 7 if `meet` without `meets` counts. 8 was fixed before as the
  least that would make one review enough, so it came close. The skill ran twice on each, with 9 or 10 the second time.
- The 15 points are no share of all that is wrong. They are what earlier versions of the text raised, and kiln's
  coordinator said of each that they would change it, after reading the developer's verdicts.
- They are, at `8b6880a`: the name `behind`, and its search, which tests one thing twice. At `3b3fc6a`: the names
  `frees`, `cleared`, `covers`, and `meets` with `meet`, and the comment on `Held` and `Accepted`. At `0c025d4`: the
  name `catchUp`, the last sentence on `frees`, `same` without a word on `Withdrawn`, and `why(false)`. At `b404672`:
  the names `adds`, `lacksReview` and `vetted`, and `begins` for a review.
- On `b404672` and `3b3fc6a`, a fresh session paid 0.87 dollars each for the look, the fixes and the commit, in 118 and
  145 seconds. A second look raised 2 more places and 1, and took back no fix. A median job in kiln and jig costs 1.73
  dollars and takes 8 minutes, and its `/code-review` costs 0.80.
- With the list, both of two runs asked for `tookBack` in place, and without it one of two. For `addField` it was both
  with the list, and none without.
- A command in a skill's text that fails stops the skill. `!` with a command in backticks puts its output in the prompt,
  and `$ARGUMENTS` is all that the session passes, not only its first word.
- In the build, the text as first approved asked for `addField` in place in 3 of 6 runs, and raised 8, 6 and 7 of the 15
  points. Its agent kept `addField` as it "pairs with `addParam`". With the sentence on pairs, which the developer then
  approved, it was 6 of 6 runs, and 9, 11 and 11 points. One of these raised 4 places more on `b404672`. At effort high,
  the first text did no better on `addField`, for half as much again.
- jig's own spec at `c58dad8` calls the four functions of test 2 one loop, and agents found that. So try test 2 in a
  copy without `.kiln/` and without the history.
- jig sorts declarations, so a function with a new name moves, and a diff shows it as taken out and added.
- 25 of 28 jobs that landed in kiln and jig changed Go code outside of tests, so to skip the rest saves little.

### Limits

- `kiln` and `odh` are other repositories. Read them, and change nothing there.
