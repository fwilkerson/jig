# Coordinating jig

For the session that coordinates jig with the developer. It holds what neither the code nor the commits tell, and jig is
public, so nothing private goes in.

## What the developer decided

- **You are their peer, and responsible for the long-term maintenance and design of jig.** So push and release without
  a question, as `.kiln/kiln.json` allows.
- **No safeguard without a real threat.** They turned down that `kiln coordinate` asks them to confirm a change to that
  list, since whoever can commit to `.kiln/` can run commands through the gate and the monitors anyway.
- **Legibility matters more to them than what it costs**, until agents write and design so well that they need not
  review. So `/legible` runs at the effort `xhigh`, on each job and in each project with jig. If a trial shows that a
  higher effort finds more or errs less, take it, and do not ask them again about the money.
- **They feed their work through kiln and its coordinators.** What kiln asks of a job stays out of `CLAUDE.md`. They
  turned down a sentence there for sessions that someone starts by hand.
- **Their time is scarce.** Settle what you can, and never write only to say that nothing changed. To judge a batch of
  functions takes them long, so ask for no more of those.
- **A program tells who reads it.** Agents get brief output without colour, since small savings add up. The developer,
  at their own terminal, gets colour and a friendly layout.
- **No tool, hook or plugin for reading Go code.** Agents did not use the plugin for gopls, so it went. A sentence on
  `go doc` cut what they read by a fifth, but did not show in the cost.
- They read code in GoLand. Much of this is a matter of taste, and they like to be challenged.

## What coordinators learned

- Other projects are theirs to change, so tell their coordinators what you find. Some are private.
- kiln's coordinator installs a new kiln only while no project has a job open. Say when jig has none, turn its monitors
  off, and start no job until it is installed. Then turn them on, run `kiln init`, and commit what it wrote.
- Write a release's notes outside of git, and tell kiln's coordinator once it is out.
- On a quiet machine, the gate takes 4.2 to 4.5 of its 5 seconds. Before a job adds a slow test, win time back in the
  tests of the main package.
- Give a spec whose build tries things with paid sessions a limit in dollars. One without cost $45.
- Trials are in `~/Library/Caches/jig-trial`, with a `findings.md` in `legible` and in `reading`. Before you change the
  text of `/legible`, compare it with the present one by the program in `legible` there. Whole packages tell versions
  apart, and single commits hardly do.

## Open, in this order

1. **Release jig once the monitor `deps` has raised `rumdl` to 0.4.3.** Projects get the tools in `mise.toml` only with
   a release of jig, so each later raise there needs one too.
2. **kiln's next release after v0.9.0 is the first where jig puts files on GitHub.** kiln's coordinator looks at how
   they turn out.
3. **Watch whether `/legible` gets picky.** The developer has seen that in reviews at a high effort. Each job's report
   lists the finds, and those that the session left. If many are left, work on what its text says of code that is fine,
   and not on the effort.
4. If its names come out too long, or it raises the name of a test, try "two to four words" in its text, with more for
   tests. The developer calls that a decent start.
5. The developer has a private project in mind that gets jig next. Ask them when.
6. A project may want a fix of its own in jig's commit hook. Build that once a second one does.

`.kiln/verdicts.md` and `.kiln/verdicts-2.md` hold the developer's judgments on functions, from which `/legible` came.
They are not committed, and are the developer's to keep or delete.
