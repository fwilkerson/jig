package setup

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGolandUsesJigFailsOnInvalidXML(t *testing.T) {
	valid := golandWithJig("<project version=\"4\">\n</project>")

	for _, text := range []string{"", valid + "\n>>>>>>> theirs\n", valid + valid} {
		if _, err := golandUsesJig(text); err == nil {
			t.Errorf("golandUsesJig passes, want an error for\n%s", text)
		}
	}
}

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
		"a config that is off": {
			start + setting + strings.Replace(another, ".golangci.yml", ".config/jig/golangci.yml", 1) + "\n  </component>" + end,
			start + setting + jigs + end,
		},
	} {
		if usesJig, err := golandUsesJig(tc.old); usesJig || err != nil {
			t.Errorf("%s: golandUsesJig = %t, %v, want false", name, usesJig, err)
		}

		if got := golandWithJig(tc.old); got != tc.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, tc.want)
		}
	}
}

func TestSetUpGoLandNeedsIdeaDirectory(t *testing.T) {
	p := project{root: t.TempDir()}

	wrote, todo := p.setUpGoLand()
	if p.find([]string{".idea"}) != "" || wrote != nil || todo != nil {
		t.Errorf("without .idea, setUpGoLand wrote %q and left %q to do, want nothing", wrote, todo)
	}
}

// TestSetUpGoLandTurnsLintOn has a project whose golinter.xml names jig's config already, so that only the profile is
// left to change.
func TestSetUpGoLandTurnsLintOn(t *testing.T) {
	const (
		start = "<component name=\"InspectionProjectProfileManager\">\n  <profile version=\"1.0\">\n" +
			"    <option name=\"myName\" value=\"Project Default\" />\n"
		others = "    <inspection_tool class=\"CssUnusedSymbol\" enabled=\"false\" level=\"WARNING\" enabled_by_default=\"false\" />\n" +
			"    <inspection_tool class=\"HttpUrlsUsage\" enabled=\"true\" level=\"WARNING\" enabled_by_default=\"true\">\n" +
			"      <scope name=\"Pages\" level=\"WARNING\" enabled=\"false\" />\n    </inspection_tool>\n"
		on   = "    <inspection_tool class=\"GoLinter\" enabled=\"true\" level=\"WARNING\" enabled_by_default=\"true\" />\n"
		off  = "    <inspection_tool class=\"GoLinter\" enabled=\"false\" level=\"WARNING\" enabled_by_default=\"false\" />\n"
		end  = "  </profile>\n</component>"
		ides = "<component name=\"InspectionProjectProfileManager\">\n  <settings>\n" +
			"    <option name=\"USE_PROJECT_PROFILE\" value=\"false\" />\n  </settings>\n</component>"
	)

	for name, tc := range map[string]struct{ old, choice, want string }{
		"no profile":                  {"", "", start + on + end},
		"a profile that says off":     {start + off + end, "", start + off + end},
		"a profile with others":       {start + others + end, "", start + others + on + end},
		"the profile of all projects": {start + end, ides, start + end},
	} {
		p := project{root: t.TempDir()}

		for path, text := range map[string]string{
			golandSettings: golandWithJig("<project version=\"4\">\n</project>"), golandProfile: tc.old, golandProfileChoice: tc.choice,
		} {
			if text == "" {
				continue
			}

			if err := os.MkdirAll(filepath.Dir(p.path(path)), 0o755); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(p.path(path), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		var want []string
		if tc.want != tc.old {
			want = []string{golandProfile}
		}

		wrote, todo := p.setUpGoLand()
		if got := p.read([]string{golandProfile})[golandProfile]; got != tc.want || !slices.Equal(wrote, want) || todo != nil {
			t.Errorf("%s: wrote %q, left %q to do, and the profile is\n%s\nwant %q, nothing, and\n%s", name, wrote, todo, got, want, tc.want)
		}
	}
}
