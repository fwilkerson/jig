# Whoever sees a test fail reads two lines of advice that mostly have nothing to do with it

After each test failure, `jig check` and `jig test` print the same advice about variables and file paths, whatever the
failure was. An agent reads it on every failed run, and may look for a cause where there is none.

## How I saw it

With jig v0.4.0, in a project whose only failing test compares two numbers:

```go
func TestY(t *testing.T) {
	t.Parallel()

	if got := broke.Y(); got != 2 {
		t.Errorf("Y() = %d, want 2", got)
	}
}
```

`go tool jig test` printed this. The test reads no variable and opens no file:

```text
--- FAIL: TestY (0.00s)
    b_test.go:13: Y() = 1, want 2
FAIL
FAIL	example.com/shop/broke	0.083s
FAIL

jig: tests see only a few of the variables that are set here. Set another that they need under [env] in mise.toml.
And the paths that runtime.Caller gives are not on disk, so tests have to find files from their working directory.
jig: these found a problem: go test.
```

A person at a terminal gets the two lines too, and so does `go tool jig test ./broke`. They come from `testCheck` in
`internal/setup/test.go`, which goes by nothing but that a test failed.

## What should happen

- A failure that has nothing to do with variables or paths shows no advice about them.
- Someone whose test passes with `go test` and fails with jig, for want of a variable of their shell or for a path from
  `runtime.Caller`, still learns why, and what to do.
- What jig says then is as short as it can be.
