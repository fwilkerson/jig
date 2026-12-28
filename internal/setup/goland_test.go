package setup

import (
	"strings"
	"testing"
)

// TestGolandWithJigKeepsOtherSettings has GoLand use jig's config in files that hold settings of the developer's own.
func TestGolandWithJigKeepsOtherSettings(t *testing.T) {
	const (
		start = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<project version=\"4\">\n" +
			"  <component name=\"GoLinterFmtOnSave\">\n    <option name=\"enabledOnSave\" value=\"true\" />\n  </component>\n"
		end     = "\n</project>"
		setting = "  <component name=\"GoLinterSettings\">"
		own     = "\n    <option name=\"concurrency\" value=\"8\" />\n    <option name=\"enabledLinters\">\n      <list>\n" +
			"        <option value=\"lll\" />\n      </list>\n    </option>"
		jigs = "\n    <option name=\"customConfigFile\" value=\"$PROJECT_DIR$/.config/jig/golangci.yml\" />\n" +
			"    <option name=\"fastOnly\" value=\"false\" />\n    <option name=\"useCustomConfigFile\" value=\"true\" />\n" +
			"  </component>"
		another = "\n    <option name=\"customConfigFile\" value=\"$PROJECT_DIR$/.golangci.yml\" />"
		use     = "\n    <option name=\"useCustomConfigFile\" value=\"true\" />\n  </component>"
	)

	for name, tc := range map[string]struct{ old, want string }{
		"no config":       {start + strings.TrimSuffix(end, "\n"), start + setting + jigs + end},
		"another config":  {start + setting + another + own + use + end, start + setting + own + jigs + end},
		"an empty choice": {start + "  <component name=\"GoLinterSettings\" />" + end, start + setting + jigs + end},
	} {
		if got := golandWithJig(tc.old); got != tc.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tc.want)
		}
	}
}
