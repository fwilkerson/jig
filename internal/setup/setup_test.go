package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectsOwnLefthookOutputStays(t *testing.T) {
	t.Parallel()

	const extends = "extends: [shared.yml, .config/jig/lefthook.yml]\n"

	for name, tc := range map[string]struct {
		files map[string]string
		stays bool // whether lefthook has to go by a setting of the project's
	}{
		"none":                {map[string]string{"lefthook.yml": extends}, false},
		"in the config":       {map[string]string{"lefthook.yml": extends + "output: [summary]\n"}, true},
		"in JSON":             {map[string]string{"lefthook.json": "{\n  \"output\": [\"summary\"]\n}\n"}, true},
		"in an extended file": {map[string]string{"lefthook.yml": extends, "shared.yml": "output: [summary]\n"}, true},
		"in a script": {map[string]string{
			"lefthook.yml": extends + "pre-commit:\n  jobs:\n    - run: |\n        output=$(make lint)\n",
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			p := project{root: t.TempDir()}
			tc.files["go.mod"] = "module example.com/shop\n\ngo 1.27.2\n"

			for file, text := range tc.files {
				if err := os.WriteFile(filepath.Join(p.root, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			config, err := p.config()
			if err != nil {
				t.Fatal(err)
			}

			if silent := strings.Contains(config[lefthookConfig], "\noutput: false\n"); silent == tc.stays {
				t.Errorf("jig's file sets output = %t, want %t:\n%s", silent, !tc.stays, config[lefthookConfig])
			}
		})
	}
}
