package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLegible has jig write the skill, and check it, in projects that treat it in different ways.
func TestLegible(t *testing.T) {
	t.Parallel()

	const own = "---\nname: legible\n---\n\nLook at the names.\n"

	text, err := files.ReadFile("files/legible.md")
	if err != nil {
		t.Fatal(err)
	}

	jigs := string(text)
	old := strings.Replace(jigs, "Most code is fine", "Most code was fine", 1)

	for name, tc := range map[string]struct {
		files  map[string]string
		want   string // the skill after jig init
		before bool   // whether jig check finds no fault with the files before that
	}{
		"none":                       {nil, jigs, false},
		"of an older jig":            {map[string]string{legibleSkill: old}, jigs, false},
		"ignored, as in a new clone": {map[string]string{".gitignore": ".claude/\n"}, jigs, true},
		"ignored, of an older jig":   {map[string]string{".gitignore": ".claude/\n", legibleSkill: old}, jigs, false},
		"ignored by the developer alone": {map[string]string{
			".git/config": "[core]\n\texcludesFile = mine\n", "mine": ".claude/\n",
		}, jigs, false},
		"no way to write it":         {map[string]string{".claude": "a file\n"}, "", false},
		"the project's own":          {map[string]string{legibleSkill: own}, own, true},
		"a command of the project's": {map[string]string{".claude/commands/legible.md": own}, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			p := project{root: t.TempDir(), out: &out, jigMise: jigMise}
			if _, err := p.output("git", "init", "--quiet"); err != nil {
				t.Fatal(err)
			}

			write := func(file, text string) {
				if err := os.MkdirAll(filepath.Dir(p.path(file)), 0o750); err != nil {
					t.Fatal(err)
				}

				if err := os.WriteFile(p.path(file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write("go.mod", "module example.com/shop\n\ngo 1.27.2\n")

			for file, text := range tc.files {
				write(file, text)
			}

			p.ownFilesCurrent()

			if passes := !strings.Contains(out.String(), legibleSkill); passes != tc.before {
				t.Errorf("jig check finds no fault with the skill = %t, want %t:\n%s", passes, tc.before, out.String())
			}

			if _, _, err := p.writeConfig(); err != nil {
				t.Fatal(err)
			}

			if got := p.read([]string{legibleSkill})[legibleSkill]; got != tc.want {
				t.Errorf("jig init leaves the skill as\n%s\nwant\n%s", got, tc.want)
			}

			// rumdl would wrap jig's skill by the project's own rules, and jig check would then fail.
			if picked := len(p.pick([]string{legibleSkill}).markdown) > 0; picked != (tc.want == own) {
				t.Errorf("jig holds the skill to the project's Markdown rules = %t", picked)
			}
		})
	}
}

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

			p := project{root: t.TempDir(), jigMise: jigMise}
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

// It asks the real mise, whose names for what it prints jig has to match.
func TestTodoNamesWhatTakesThePlaceOfJigs(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("mise"); err != nil {
		t.Skip("mise is not on PATH")
	}

	p := project{root: t.TempDir()}

	for file, text := range map[string]string{
		miseConfig:  "[tools]\nrumdl = \"0.4.2\"\n\n[tasks.check]\nrun = \"go tool jig check\"\n",
		"mise.toml": "[tools]\nrumdl = \"0.4.1\"\n\n[tasks.check]\nrun = \"make\"\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p.path(file)), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(p.path(file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	_, tasks, err := p.taskTodo()
	if err != nil {
		t.Fatal(err)
	}

	versions, err := p.versionTodo()
	if err != nil {
		t.Fatal(err)
	}

	got := strings.Join(append(tasks, versions...), "\n")
	want := "mise.toml has a task named check, which hides jig's. Rename it, or go on running jig's with go tool jig " +
		"check.\nmise.toml has rumdl 0.4.1, and jig's config is for 0.4.2. Take it out there, or some checks may fail."

	if got != want {
		t.Errorf("jig init says to do\n%s\nwant\n%s", got, want)
	}
}

// jigMise has a version of each tool, as jig's own mise.toml has to.
const jigMise = "golangci-lint = \"1.2.3\"\nlefthook = \"1.2.3\"\nrumdl = \"1.2.3\"\n"
