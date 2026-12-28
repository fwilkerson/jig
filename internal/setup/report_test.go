package setup

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/fwilkerson/jig/capture"
)

// TestReportForAPerson shows a line for each check in the order in which they end, and the problems in their own order.
func TestReportForAPerson(t *testing.T) {
	t.Parallel()

	sorted := make(chan struct{})
	checks := []check{
		{"go test", func(p project) (bool, string) {
			<-sorted
			p.printf("--- FAIL: TestCart (0.00s)\n    cart_test.go:10: the total is 3\n")

			return false, "Set the variable."
		}},
		{"rumdl", func(project) (bool, string) { <-sorted; return false, "Fix it." }},
		{"jig sort", func(p project) (bool, string) {
			p.printf("cart.go:7: Checkout is out of order\n")
			return false, "Fix it."
		}},
	}

	// The last check has to show its line before the others go on.
	out := &signal{after: "jig sort", then: func() { close(sorted) }}

	if err := (project{out: out}).report(checks, out, Style{Person: true, Color: true}); !errors.Is(err, ErrFound) {
		t.Errorf("report = %v, want %v", err, ErrFound)
	}

	lines, problems, _ := strings.Cut(regexp.MustCompile(`\d+\.\ds`).ReplaceAllString(out.String(), "0.0s"), "\n\n")
	if want := "\x1b[31m✗\x1b[0m jig sort  \x1b[2m0.0s\x1b[0m\n"; !strings.HasPrefix(lines, want) ||
		strings.Count(lines, "✗") != 3 {
		t.Errorf("the lines of the checks are\n%q\nwant 3, and the first of them\n%q", lines, want)
	}

	const want = "\x1b[1mgo test\x1b[0m\n  --- FAIL: TestCart (0.00s)\n      \x1b[36mcart_test.go:10\x1b[0m: the total is 3\n\n" +
		"\x1b[1mrumdl\x1b[0m\n\n" +
		"\x1b[1mjig sort\x1b[0m\n  \x1b[36mcart.go:7\x1b[0m: Checkout is out of order\n\n" +
		"Set the variable.\nFix it.\n"
	if problems != want {
		t.Errorf("below the lines stands\n%q\nwant\n%q", problems, want)
	}

	out = &signal{}
	_ = project{out: out}.report([]check{{"jig sort", func(p project) (bool, string) {
		p.printf("cart.go:7: Checkout is out of order: it goes above parse.\n")
		return false, "Run go tool jig fix to fix what a tool can."
	}}}, out, Style{Person: true})
	capture.Text(t, "a failed check at a terminal without colour", regexp.MustCompile(`\d+\.\ds`).ReplaceAllString(out.String(), "0.0s"))
}

// signal calls then once it holds the text after.
type signal struct {
	bytes.Buffer

	after string
	then  func()
}

func (s *signal) Write(b []byte) (int, error) {
	n, err := s.Buffer.Write(b)
	if s.then != nil && strings.Contains(s.String(), s.after) {
		s.then()
		s.then = nil
	}

	return n, err
}
