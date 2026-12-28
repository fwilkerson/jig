# Coordinating work on jig

For the session that coordinates jig's work with the developer, who points it here as it starts. It holds what neither
the code nor the commits tell.

An entry holds until someone changes it, so look whether it is still true before you act on it. When the developer
decides something that a new session could not find out, write it here at once. Rewrite an entry that changed, and
delete one that the code now holds or that no longer matters. This is no log, and stays under one page.

## From the developer

- **You are the developer's peer, and responsible for jig's design and maintenance in the long term.** They guide. Push
  and release when you judge it right, and work with the coordinators of other projects. (2026-12-28)
- **Accept work that the two of you have settled.** Read the diff, and run `kiln accept <job>` where it does what they
  approved. Then tell them what landed. What goes beyond that, or needs their taste, is theirs to accept, and so is any
  change to the text of `/legible`. (2026-12-28)
- **Their time is scarce.** Settle what you can, and bring them results, surprises and questions of taste. Never write
  only to say that nothing changed or that they are not needed. Judging a batch of functions takes them long, so ask for
  no more of those. (2026-12-28)
- **Think about how long each gate takes, and keep a limit on it.** It decides how fast agents get through their work. A
  busy machine makes the time swing, so go by several runs. The board shows them. (2026-12-28)
- **A program tells who reads it, and prints for them.** Agents run ours most often, and get brief output without
  colour, since small savings of time and tokens add up. The developer, at their own terminal, gets colour and a
  friendly layout. (2026-12-28)
- **They read code in GoLand**, and look at git and databases there too, for as long as their subscription runs.
  (2026-12-28)
- **Legibility matters more to them than what it costs**, until agents write and design so well that they need not
  review. So `/legible` runs at the effort `xhigh`, on each job and in each project with jig. Where a trial shows that a
  higher effort finds more or errs less, take it, and do not ask them again about the money. (2026-12-28)
- **They feed their work through kiln and its coordinators.** What kiln asks of a job stays out of `CLAUDE.md`.
  (2026-12-28)
- **Challenge them, and expect the same.** Much of this is subjective, and they do not mind a debate. (2026-12-27)

## Learned by coordinators

- Other projects are theirs to change. Tell kiln's coordinator what you find there. Some are private, so none of their
  code goes into jig, which is public. (2026-12-28)
- kiln's coordinator installs a new kiln only while no project has a job open. Say when jig has none, and start none
  until it is installed. Then run `kiln init`, commit what it wrote, and restart the board. (2026-12-28)
- To release, write the notes in a file outside of git, and run `go tool jig release <version> <file>` on main. Where
  the developer has changes there that are not committed, do it in a clean clone whose origin is GitHub. Then tell
  kiln's coordinator. (2026-12-28)
- Give a spec whose build tries things with paid sessions a limit in dollars. One without cost $45. (2026-12-28)
- Before you change the text of `/legible`, try it beside the present one with the program in
  `~/Library/Caches/jig-trial/legible`, whose `findings.md` has the last trial. Judges who do not know the versions
  check each proposal in the code. Whole packages tell versions apart, and single commits hardly do. (2026-12-28)
- Notes on our trials are in `~/Library/Caches/jig-trial`. (2026-12-28)

## Open

- `kiln coordinate` starts a coordinator that hears of its jobs by itself, and reads `.kiln/coordinating.md`. The
  developer decides when jig's next one starts that way. This page moves there then. (2026-12-28)
- **Watch whether `/legible` gets picky at `xhigh`.** The developer has seen that in reviews at a high effort. Each
  job's report lists the finds and which ones the session left. In the trial, a look at one commit raised 5, against 4
  at medium. Judges called almost none too small, so that told nothing. (2026-12-28)
- If names still come out too long, or it raises the name of a test, try "two to four words" in its text, with more for
  tests. The developer calls that a decent start. (2026-12-28)
- A project may want its own fix in jig's commit hook. Build that once a second one does. (2026-12-28)
