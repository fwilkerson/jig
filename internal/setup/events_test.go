package setup

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/fwilkerson/jig/internal/prose"
)

// TestEventsWithoutAReport passes events on whose line go split within a report.
func TestEventsWithoutAReport(t *testing.T) {
	t.Parallel()

	var given strings.Builder

	add := func(ev event) string {
		ev.Package, ev.Test = "example.com/shop/cart", "TestCart"

		line, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}

		given.WriteString(string(line) + "\n")

		return string(line) + "\n"
	}

	report := prose.Report("example.com/shop/cart", "TestCart", []byte("a cart"))[0]
	want := add(event{Action: "output", Output: "no newline"}) + add(event{Action: "run"})
	add(event{Action: "output", Output: "the total " + report[:20]})
	add(event{Action: "output", Output: report[20:]})

	pass := add(event{Action: "pass"})
	end := given.Len()
	want += add(event{Action: "output", Output: "the total "}) + pass

	var out strings.Builder

	events := &testEvents{out: &out, args: testArgs{json: true}}
	if _, err := events.Write([]byte(given.String()[:end])); err != nil {
		t.Fatal(err)
	}

	if out.String() != want {
		t.Errorf("jig passes on\n%s\nwant\n%s", &out, want)
	}

	if len(events.packages[0].reports.Captures) != 1 {
		t.Error("jig did not see the report")
	}
}
