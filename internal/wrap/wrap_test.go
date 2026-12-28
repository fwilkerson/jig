package wrap

import (
	"strings"
	"testing"
)

func TestComments(t *testing.T) {
	t.Parallel()

	// With "// " and a space, 24 of these words take 122 columns, and 23 take 117.
	words := func(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

	for name, tc := range map[string]struct{ src, want string }{
		"a paragraph is wrapped, and the others stay": {
			src:  "// Short\n// lines.\n//\n// " + words(24) + "\n// more words\n//\n// Short\n// lines.\nvar a int\n",
			want: "// Short\n// lines.\n//\n// " + words(23) + "\n// word more words\n//\n// Short\n// lines.\nvar a int\n",
		},
		"the last word is not alone": {
			src:  "// " + words(24) + "\nvar a int\n",
			want: "// " + words(22) + "\n// word word\nvar a int\n",
		},
		"a tab counts as four columns": {
			src:  "func a() {\n\t// " + words(23) + "\n\t// b\n}\n",
			want: "func a() {\n\t// " + words(22) + "\n\t// word b\n}\n",
		},
		"a letter of several bytes counts as one column": {
			src: "// " + strings.Repeat("ä", 117) + "\nvar a int\n",
		},
		"a list in a doc comment": {
			src: "// List:\n//   - " + words(24) + "\n//     more words\n//   - b\n//  1. " + words(24) + "\n//     c\nvar a int\n",
			want: "// List:\n//   - " + words(22) + "\n//     word word more words\n//   - b\n//  1. " + words(22) +
				"\n//     word word c\nvar a int\n",
		},
		"a list that is not indented": {
			src:  "// - a\n// - " + words(24) + "\n// * " + words(24) + " c\nvar a int\n",
			want: "// - a\n// - " + words(22) + "\n//   word word\n// * " + words(23) + "\n//   word c\nvar a int\n",
		},
		"no line starts as a list item does": {
			src:  "// " + words(23) + " 10. b c\nvar a int\n",
			want: "// " + words(22) + "\n// word 10. b c\nvar a int\n",
		},
		"code and a directive below a paragraph": {
			src: "// " + words(24) + " run:\n//\n//\t" + words(30) + "\n//\t- " + words(30) + "\n//\n//go:embed " + words(30) +
				"\nvar a int\n",
			want: "// " + words(23) + "\n// word run:\n//\n//\t" + words(30) + "\n//\t- " + words(30) + "\n//\n//go:embed " + words(30) +
				"\nvar a int\n",
		},
		"code that spaces indent": {
			src: "// Run:\n//\n//   a " + words(30) + "\n//   - " + words(30) + "\nvar a int\n",
		},
		"code that is not indented": {
			src: "// if " + words(30) + " {\n// a()\n// }\nvar a int\n",
		},
		"statements that are not indented": {
			src: "// foo(\"" + words(30) + "\")\n// return x\nvar a int\n",
		},
		"markers for tools": {
			src: "// +kubebuilder:object:root=true\n// +kubebuilder:printcolumn:description=\"" + words(30) + "\"\n//\n// @Summary a\n// @Param " +
				words(30) + "\n//\n// Copyright " + words(30) + "\n// SPDX-License-Identifier: MIT\nvar a int\n",
		},
		"text right below a list": {
			src:  "//   - " + words(24) + "\n// After the list.\nvar a int\n",
			want: "//   - " + words(22) + "\n//     word word\n// After the list.\nvar a int\n",
		},
		"code in a list item": {
			src:  "// - Run:\n//\n//\ta\n//\n//   - b " + words(23) + "\nvar a int\n",
			want: "// - Run:\n//\n//\ta\n//\n//   - b " + words(21) + "\n//   word word\nvar a int\n",
		},
		"a line that may go on below": {
			src: "// TODO: " + words(30) + "\n//   more\nvar a int\n",
		},
		"a table":                 {src: "// | " + words(30) + " |\n// |---|\n// a  b " + words(30) + "\nvar a int\n"},
		"a heading":               {src: "// # " + words(30) + "\nvar a int\n"},
		"a word that is too long": {src: "// See " + words(30) + " https://" + strings.Repeat("a", 120) + "\nvar a int\n"},
		"a comment behind code": {
			src: "var a int // " + words(30) + "\n",
		},
		"a block comment, and text in a string": {
			src: "/*\n" + words(30) + "\n*/\nvar a = `\n// " + words(30) + "\n`\n",
		},
		"C code": {src: "// int a; " + words(30) + "\nimport \"C\"\n"},
	} {
		if tc.want == "" {
			tc.want = tc.src
		}

		const clause = "package p\n\n"

		got, err := Comments([]byte(clause + tc.src))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		if string(got) != clause+tc.want {
			t.Errorf("%s: Comments returned\n%s\nwant\n%s", name, got, clause+tc.want)
		}

		if again, err := Comments(got); err != nil || string(again) != string(got) {
			t.Errorf("%s: a second time, Comments returned %v and\n%s\nwant no change", name, err, again)
		}
	}
}
