package prose

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestCaptures(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"shop/testdata/shown/TestShop/a_case.txtar", "shop/testdata/shown/notes.md",
		"testdata/x.txtar", "shop/testdata/shown/.#TestShop.txtar", "shop/testdata/shown/_old.txtar",
		".dot/testdata/shown/TestShop.txtar", "vendor/x/testdata/shown/TestShop.txtar"} {
		write(t, root, path, "x\n")
	}

	got, err := Captures(root)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{filepath.Join(root, "shop/testdata/shown/TestShop/a_case.txtar")}; !slices.Equal(got, want) {
		t.Errorf("Captures = %q, want %q", got, want)
	}
}

func TestMessages(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")
	write(t, root, "shop.go", `package shop

import (
	"errors"
	"fmt"
)

const refused = "the restaurant refused your order"

type problem struct{ msg string }

func Show(p problem) { fmt.Println(p.msg) }

func fail(format string, args ...any) error { return fmt.Errorf("shop: "+format, args...) }

func Run(id int, name string) error {
	say := func(s string) { fmt.Print(s) }
	say("closed today")
	Show(problem{msg: "no courier came"})
	fmt.Println(refused)
	fmt.Println("hello, " + name + "!")
	fmt.Println("%d%%", 3) //jig:internal
	//jig:internal
	_ = errors.New("an internal error")
	_ = fmt.Sprintf("%s/%d", name, id)
	_ = fmt.Appendf(nil, "file content %d", id)
	return fail("no order %d", id)
}
`)
	write(t, root, "shop_test.go", "package shop\n\nimport \"fmt\"\n\nfunc ExampleRun() { fmt.Println(\"a test\") }\n")

	unshown := func() []string {
		all, err := Messages(root)
		if err != nil {
			t.Fatal(err)
		}

		var got []string

		for _, m := range all {
			if m.Capture == "" {
				got = append(got, fmt.Sprintf("%s:%d %q", m.Path, m.Line, m.Text))
			} else if m.Capture != "testdata/shown/TestRun.txtar" {
				t.Errorf("%q is shown in %q", m.Text, m.Capture)
			}
		}

		return got
	}

	want := []string{
		`shop.go:8 "the restaurant refused your order"`, `shop.go:14 "shop: %v"`, `shop.go:18 "closed today"`,
		`shop.go:19 "no courier came"`, `shop.go:21 "hello, %v!"`, `shop.go:27 "no order %d"`,
	}
	if diff := cmp.Diff(want, unshown()); diff != "" {
		t.Errorf("the messages with no capture at all differ (-want +got):\n%s", diff)
	}

	write(t, root, "testdata/shown/TestRun.txtar", "TestRun shows each state below.\n-- a refusal --\n"+
		"shop: no order\n  42\nthe restaurant refused your order\n")

	if diff := cmp.Diff(want[2:5], unshown()); diff != "" {
		t.Errorf("the messages no capture holds differ (-want +got):\n%s", diff)
	}
}

func TestMessagesFollowsEachMessage(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")
	write(t, root, "menu/menu.go", `package menu

import "fmt"

type (
	Item  struct{ Name string }
	Order struct{ Name, Note string }
)

func Show(o Order) { fmt.Println(o.Note) }
`)
	write(t, root, "shop.go", `package shop

import (
	"fmt"

	"example.com/shop/menu"
)

var beans, extra = menu.Item{Name: "espresso beans"}, menu.Order{Name: "milk"}

type drink struct{ name string }

type problem struct{ name string }

func show(p problem) { fmt.Println(p.name) }

func Run(id int, hint string) error {
	_ = drink{name: "a latte"}
	show(problem{name: "no courier came"})
	menu.Show(menu.Order{Note: "sold out"})
	fmt.Println("cache miss") //jig:internal
	fmt.Println("closed today")
	return fmt.Errorf("no order %d: "+hint, id)
}
`)
	write(t, root, "testdata/shown/TestRun.txtar",
		"TestRun shows each state below.\n-- a refusal --\nno order 42: look again\n")

	all, err := Messages(root)
	if err != nil {
		t.Fatal(err)
	}

	var got []string

	for _, m := range all {
		if m.Capture == "" {
			got = append(got, m.Text)
		}
	}

	if diff := cmp.Diff([]string{"no courier came", "sold out", "closed today"}, got); diff != "" {
		t.Errorf("the messages that no capture shows differ (-want +got):\n%s", diff)
	}
}

// A module may hold a func that no name reaches, and code that calls C. Messages once failed on each.
func TestMessagesReadsEachModule(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"a func assigned to the blank name": {
			"shop.go": "package shop\n\nimport \"errors\"\n\nfunc Run() error {\n\t_ = func() {}\n\treturn errors.New(\"closed today\")\n}\n",
		},
		"a field of a type in a file that imports C": {
			"menu/menu.go": "package menu\n\n// int one(void) { return 1; }\nimport \"C\"\nimport \"fmt\"\n\ntype Order struct{ Note string }\n\nfunc Show(o Order) { fmt.Println(o.Note, C.one()) }\n",
			"shop.go":      "package shop\n\nimport \"example.com/shop/menu\"\n\nfunc Run() { menu.Show(menu.Order{Note: \"closed today\"}) }\n",
		},
		"the text of a page built with gomponents": {
			"go.mod": "module example.com/shop\n\ngo 1.27\n\nrequire maragu.dev/gomponents v1.4.0\n\n" +
				"replace maragu.dev/gomponents => ./gomponents\n",
			"gomponents/go.mod":        "module maragu.dev/gomponents\n\ngo 1.27\n",
			"gomponents/gomponents.go": "package gomponents\n\nfunc Text(t string) any { return t }\n\nfunc Raw(t string) any { return t }\n",
			"shop.go":                  "package shop\n\nimport g \"maragu.dev/gomponents\"\n\nfunc Page() []any { return []any{g.Text(\"closed today\"), g.Raw(\"<br>\")} }\n",
		},
		"a func in a file that imports C": {
			"c.go":    "package shop\n\n// int one(void) { return 1; }\nimport \"C\"\n\nfunc one() int { return int(C.one()) }\n",
			"shop.go": "package shop\n\nimport \"errors\"\n\nfunc Run() (int, error) { return one(), errors.New(\"closed today\") }\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "go.mod", "module example.com/shop\n\ngo 1.27\n")

			for path, src := range files {
				write(t, root, path, src)
			}

			got, err := Messages(root)
			if err != nil {
				t.Fatal(err)
			}

			if len(got) != 1 || got[0].Text != "closed today" {
				t.Errorf("Messages = %v; want the message \"closed today\" alone", got)
			}
		})
	}
}

// TestStale holds that Stale judges a capture by its top-level test alone. The source cannot settle which subtests run.
func TestStale(t *testing.T) {
	const oneTest = "package shop\n\nimport \"testing\"\n\n" +
		"func TestRun(t *testing.T) { t.Run(\"live\", func(*testing.T) {}) }\n"
	for name, tc := range map[string]struct {
		files map[string]string
		// captures are paths under testdata/shown of the directory shop.
		captures, want []string
	}{
		"a test that is gone": {
			files:    map[string]string{"shop/shop_test.go": oneTest},
			captures: []string{"TestGone.txtar", "TestGone/a_case.txtar", "TestGone/live.txtar", "TestRun.txtar"},
			want:     []string{"TestGone.txtar", "TestGone/a_case.txtar", "TestGone/live.txtar"},
		},
		"a subtest that a helper in another package names": {
			files: map[string]string{
				"kit/kit.go": "package kit\n\nimport \"testing\"\n\n" +
					"func Run(t *testing.T, node string, f func(*testing.T)) { t.Run(\"over-http\", f) }\n",
				"shop/shop_test.go": "package shop\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/kit\"\n)\n\n" +
					"func TestMove(t *testing.T) { kit.Run(t, \"a node\", func(t *testing.T) {}) }\n",
			},
			captures: []string{"TestMove/over-http.txtar", "TestMove/over-http/a_case.txtar"},
		},
		"a subtest that no string names": {
			files:    map[string]string{"shop/shop_test.go": oneTest},
			captures: []string{"TestRun/gone.txtar", "TestRun/live.txtar", "TestRun/live/gone.txtar"},
		},
		"files that go test ignores": {
			files: map[string]string{
				"shop/shop_test.go":   oneTest,
				"shop/.#shop_test.go": "an editor's lock, not Go",
				"shop/_old_test.go":   "package shop\n\nimport \"testing\"\n\nfunc TestGone(t *testing.T) {}\n",
			},
			captures: []string{"TestGone.txtar", "TestRun.txtar"},
			want:     []string{"TestGone.txtar"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for path, src := range tc.files {
				write(t, root, path, src)
			}

			for _, path := range tc.captures {
				write(t, root, "shop/testdata/shown/"+path, "x\n")
			}

			stale, err := Stale(root)
			if err != nil {
				t.Fatal(err)
			}

			var got []string

			for _, path := range stale {
				rel, err := filepath.Rel(filepath.Join(root, "shop/testdata/shown"), path)
				if err != nil {
					t.Fatal(err)
				}

				got = append(got, filepath.ToSlash(rel))
			}

			slices.Sort(got)

			if !slices.Equal(got, tc.want) {
				t.Errorf("Stale = %q, want %q", got, tc.want)
			}
		})
	}
}

func write(t *testing.T, root, path, body string) {
	t.Helper()

	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
