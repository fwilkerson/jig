package prose

import (
	"strings"
	"testing"
)

// TestReports mixes the lines of two tests that run in parallel with those of another package, whose tests one of them
// runs and shows with t.Log.
func TestReports(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a long page ", 1000)
	cart := Report("example.com/shop/cart", "TestCart", []byte(long))
	page := Report("example.com/shop/cart", "TestPage", []byte("page "+long))

	var lines []string
	for i := range page {
		lines = append(lines, page[i])
		if i < len(cart) {
			lines = append(lines, cart[i])
		}
	}

	for _, line := range Report("example.com/shop/tax", "TestTax", []byte("tax")) {
		lines = append(lines, "        "+line)
	}

	reports := Reports{Package: "example.com/shop/cart"}
	rest := reports.Cut("  no newline" + lines[0])

	for _, line := range append(lines[1:], "PASS\n") {
		rest += reports.Cut(line)
	}

	if want := "  no newlinePASS\n"; rest != want {
		t.Errorf("the tests also print %q, want %q", rest, want)
	}

	for name, want := range map[string]string{
		"testdata/shown/TestCart.txtar": long,
		"testdata/shown/TestPage.txtar": "page " + long,
		"testdata/shown/TestTax.txtar":  "",
	} {
		if got := string(reports.Captures[name]); got != want {
			t.Errorf("%s holds %d bytes, want %d", name, len(got), len(want))
		}
	}
}
