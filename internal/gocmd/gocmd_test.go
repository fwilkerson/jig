package gocmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCommand(t *testing.T) {
	full, err := filepath.Abs("gocmd.go")
	if err != nil {
		t.Fatal(err)
	}

	const trimmed = "example.com/shop/gocmd.go"
	for name, tc := range map[string]struct{ source, goflags, stored, want string }{
		"a test built without -trimpath": {source: full, goflags: "-mod=mod", want: "-mod=mod\n"},
		"a test built with -trimpath":    {source: trimmed, goflags: "-mod=mod", want: "-mod=mod -trimpath\n"},
		"no other flag":                  {source: trimmed, want: "-trimpath\n"},
		"a flag that go env -w stored":   {source: trimmed, stored: "-mod=mod", want: "-mod=mod -trimpath\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stored := filepath.Join(t.TempDir(), "env")
			if err := os.WriteFile(stored, []byte("GOFLAGS="+tc.stored+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			t.Setenv("GOENV", stored)
			t.Setenv("GOFLAGS", tc.goflags)
			got, err := command(tc.source, t.TempDir(), "env", "GOFLAGS").Output()
			if err != nil || string(got) != tc.want {
				t.Errorf("the go command runs with GOFLAGS %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
