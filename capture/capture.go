// Package capture saves the text a program showed its user in a test, so a reviewer can read it as that user would.
// Name each state the test reaches:
//
//	func TestCheckout(t *testing.T) {
//		rec := httptest.NewRecorder()
//		shop.ServeHTTP(rec, httptest.NewRequest("GET", "/cart", nil))
//		capture.Page(t, "an empty cart", rec.Body.String())
//
//		out, _ := exec.Command("shop", "refund", "42").CombinedOutput()
//		capture.Text(t, "a refund of an order that does not exist", "$ shop refund 42\n"+string(out))
//	}
//
// When the test passes, go tool jig test and jig check write testdata/shown/TestCheckout.txtar:
//
//	TestCheckout shows each state below. go tool jig test writes this file.
//	-- an empty cart --
//	Your cart is empty.
//	-- a refund of an order that does not exist --
//	$ shop refund 42
//	shop: no order 42. Run shop orders to list them.
//
// They write it also where go takes the result of an earlier run, so a file that you changed or deleted is right again
// after the next run. Neither go test without jig, as an editor may run it, nor a run that names files in place of a
// package writes any.
//
// Check the file in, and each diff shows how the text changed. An id or a time would change the file on every run, so
// swap each for a fixed value:
//
//	out = strings.ReplaceAll(out, orderID, "ORDER-ID")
//	capture.Text(t, "a new order", out)
package capture

import (
	"io"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"testing"

	"github.com/fwilkerson/jig/internal/prose"
)

// Page saves the text a user sees on a web page, given its HTML. That includes the title and the text in form fields,
// but no hidden field or password. Page also saves text that CSS hides.
func Page(t testing.TB, state, page string) {
	t.Helper()

	text, err := visible(page)
	if err != nil {
		t.Fatal(err)
	}

	Text(t, state, text)
}

// Text saves what a program printed. state says what the user did or saw, such as "an empty cart".
func Text(t testing.TB, state, text string) {
	t.Helper()
	shown.Lock()
	defer shown.Unlock()

	if shown.states == nil {
		shown.states = map[testing.TB][]prose.State{}
	}

	if _, ok := shown.states[t]; !ok {
		t.Cleanup(func() { report(t) })
	}

	// go-cmp swaps in non-breaking spaces at random, which would change the capture on each run.
	text = strings.ReplaceAll(text, "\xc2\xa0", " ")
	shown.states[t] = append(shown.states[t], prose.State{Name: state, Text: text})
}

// stdout is where jig reads the reports. It is set at startup, since a test may put another file in the place of
// os.Stdout.
var stdout io.Writer = os.Stdout

// module is the path of the module that jig tests, and empty where go test runs without jig. A program that a test
// starts must not report too, such as the test binary itself, so the variable is gone before a test can pass it on.
var module = func() string {
	path := os.Getenv(prose.ReportVariable)
	_ = os.Unsetenv(prose.ReportVariable)

	return path
}()

var shown struct {
	sync.Mutex
	states map[testing.TB][]prose.State
}

// packageTested returns the import path of the package whose tests this binary runs.
func packageTested() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}

	return strings.TrimSuffix(info.Path, ".test")
}

// report tells jig the states that t saved, unless t failed, and forgets them. jig then writes the file, so no test
// opens one, which would tie its result to the checkout.
func report(t testing.TB) {
	shown.Lock()
	states := shown.states[t]
	delete(shown.states, t)
	shown.Unlock()

	// go keeps a result apart by the variables that are read while the tests run, and module is set before that. So
	// read the variable here too, though it is unset by now.
	_ = os.Getenv(prose.ReportVariable)

	pkg := packageTested()

	// A go test that a test starts can have the variable too. Its packages are mostly of another module.
	// Where go test names files in place of a package, go calls that command-line-arguments, whatever it is.
	ours := strings.HasPrefix(pkg+"/", module+"/")
	if t.Failed() || module == "" || !ours {
		return
	}

	for _, line := range prose.Report(pkg, t.Name(), prose.Capture(t.Name(), states)) {
		if _, err := io.WriteString(stdout, line); err != nil {
			t.Error(err)
			return
		}
	}
}
