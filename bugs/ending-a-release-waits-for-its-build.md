# jig release hangs for 5 seconds when someone ends it during the build, and so does the gate

Where `jig release` gets a `TERM` while the mise task `build-release` runs, it goes on for 5 more seconds before it says
that someone ended it. That is the `WaitDelay` of `release.command` in `internal/release/release.go`. The build seems to
outlive the signal and to hold its output open, but I did not look at the processes.

`TestReleaseFiles` has that case first, "someone ends the build", and shows it. Run alone, it takes 6.3 to 6.4 seconds,
12 times out of 12:

```sh
go test -count=1 -v -run TestReleaseFiles .
```

With a `WaitDelay` of 1 second, it takes 2.3. Within the whole gate, it is slow only in some runs. After a change to
`internal/setup`, 5 of 12 runs of `go tool jig test ./...` took 7.4 to 7.7 seconds, and the others 3.3 to 3.5. So those
5 are over the limit of 5 seconds for the gate in `CLAUDE.md`.

Whoever ends a release during its build should get their answer at once, with no process of the build left behind. The
gate should take the shorter time in each run.
