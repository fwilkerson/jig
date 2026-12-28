package setup

import "testing"

func TestTestAdvice(t *testing.T) {
	t.Parallel()

	const (
		variable = "jig: tests do not see SHOP_DB of your shell. Set what they need under [env] in mise.toml."
		path     = "jig: paths from runtime.Caller are not on disk. Find files from the test's working directory."
		command  = "jig: tests do not see the PATH of your shell. Name the command's tool under [tools] in mise.toml, or " +
			"its directory in _.path under [env]."
	)

	shell := []string{"SHOP_DB=here", "SHOP_ENV=test", "PWD=/shop", "PATH=/home/ada/bin", "_=/bin/go"}
	seen := []string{"SHOP_ENV=test", "PATH=/bin"}

	for printed, want := range map[string]string{
		"shop_test.go:9: Y() = 1, want 2":                                              "",
		"SHOP_DB is not set":                                                           variable,
		`{"Output":"\tError:\tSHOP_DB is not set\n"}`:                                  variable,
		"SHOP_DB_URL is not set":                                                       "",
		"SHOP_ENV is test, PWD is /, and _ is blank":                                   "",
		`exec: "shopctl": executable file not found in $PATH`:                          command,
		"open example.com/shop/a b.json: no such file or directory":                    path,
		`{"Output":"open example.com/shop/a.json: no such file or directory\n"}`:       path,
		"open /tmp/example.com/shop/a.json: no such file or directory":                 "",
		"open testdata/a.json: no such file or directory\nFAIL\texample.com/shop/cart": "",
		"example.com/shop/cart.go:3 +0x1d\nopen a.json: no such file or directory":     "",
		"SHOP_DB: open example.com/shop/a.json: no such file or directory":             variable + "\n" + path,
	} {
		if got := testAdvice(printed, "example.com/shop", shell, seen); got != want {
			t.Errorf("the advice after %q is\n%q\nwant\n%q", printed, got, want)
		}
	}
}
