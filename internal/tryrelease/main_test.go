package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestTry fails a jig that passes its own check but did not do its work.
func TestTry(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		main, mod string
		passes    bool
	}{
		"works":                   {sorted, "tool " + jig + "\n\nrequire " + jig + " v0.5.0\n", true},
		"leaves the order":        {unsorted, "require " + jig + " v0.5.0\n", false},
		"sets up another version": {sorted, "require " + jig + " v0.4.0\n", false},
	} {
		dir := t.TempDir()

		err := try(dir, "v0.5.0", "go run "+jig+"@latest init\n", func(string, ...string) error {
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(tc.main), 0o600); err != nil {
				return err
			}

			return os.WriteFile(filepath.Join(dir, "go.mod"), []byte(tc.mod), 0o600)
		})
		if (err == nil) != tc.passes {
			t.Errorf("a jig that %s: try = %v, want a pass = %t", name, err, tc.passes)
		}
	}
}
