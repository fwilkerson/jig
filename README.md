# jig

A style command and test helpers that hold a Go project to rules that no other tool checks:

```text
go.mod tool line      go tool style        the rules gofmt leaves out, fixed where it can

root test             repotest             Style and Shown, each a check over the whole repository
package tests         capture              Text and Page, the text a test saw the program show its user
```

It needs Go 1.27.2 or later. `go doc -all` on each package is its contract.

## Set a project up

Run this at the root of a Go module. It adds this module to `go.mod`, with a `tool` line for the command:

```sh
go get -tool github.com/fwilkerson/jig/cmd/style@main
```

jig has no release yet, so name `@main`.

## Fix the style

`go tool style` holds Go code to an order of declarations, two rules for blank lines, and a line of at most 120
columns. `go doc github.com/fwilkerson/jig/cmd/style` states each rule. The sample below ran on this file,
`order/order.go`:

```go
package order

func round(cents int) int { return (cents + 50) / 100 * 100 }

// Order is what one customer buys.
type Order struct{ Items []int }

func (o Order) Total() int {
	sum := 0
	for _, item := range o.Items {
		sum += item
	}
	return round(sum)
}
```

```text
$ go tool style -l .
order/order.go:6: Order is out of order: it goes above round. Run go tool style to fix the order.
order/order.go:13: the line breaks this rule: a blank line follows a closing brace

$ go tool style .
```

With `-l`, style changes nothing, and exits 1 when it lists a problem. Without it, style fixes the formatting, the
blank lines and the order of each file's declarations in place, and lists what it left, such as a wide line. Here it
left nothing.

Let a commit hook run it on the staged files. This `lefthook.yml` is for [lefthook](https://lefthook.dev), which adds
each fix to the commit:

```yaml
pre-commit:
  jobs:
    - name: style
      glob: "*.go"
      exclude: ["**/testdata/**"]
      run: go tool style {staged_files}
      stage_fixed: true
```

The commit fails where a problem is left for a person or an agent to fix. In CI, or in any check that throws its copy of
the code away, run `go tool style -l .`.

## Save what your program shows

A test saves the text that your program shows its user, with package [`capture`](capture). Then a reviewer or an agent
can read each error and each page as that user would, and a diff shows how the text changed:

```go
func TestRefund(t *testing.T) {
	out, _ := exec.Command("shop", "refund", "42").CombinedOutput()
	capture.Text(t, "a refund of an order that does not exist", "$ shop refund 42\n"+string(out))
}
```

When the test passes, it writes `testdata/shown/TestRefund.txtar` in its package's directory. Check that file in.
`capture.Page` takes the HTML of a page, and keeps the text that a user sees.

## Hold the repository to them

`style_test.go`, at the repository's root, calls the two checks of [`repotest`](repotest):

```go
package shop_test

import (
	"testing"

	"github.com/fwilkerson/jig/repotest"
)

// unshown is the count of messages in each file that no capture holds. Each stays until a test shows them.
var unshown = map[string]int{}

func TestShown(t *testing.T) { repotest.Shown(t, unshown) }
func TestStyle(t *testing.T) { repotest.Style(t) }
```

Run `go mod tidy` once a test imports `capture` or `repotest`. Then `go test ./...` runs the checks.

`repotest.Style` fails when `go tool style -l .` would, so it needs the `tool` line above.

`repotest.Shown` fails when a file holds more messages that no test shows than `unshown` allows, or fewer. A message is
a string that the code shows a user, such as an argument of `fmt.Errorf`. The failure lists each new one:

```text
order/order.go:31: "no order %d"
Show each new message in a test, with package capture, or end its line with //prose:internal if no user sees it.
```

`unshown` starts empty, so the first `go test` prints each file's count to hold. Lower a count as your tests show more.

## License

Copyright 2026 Frank Wilkerson. Licensed under the Apache License, Version 2.0, in [LICENSE](LICENSE).
