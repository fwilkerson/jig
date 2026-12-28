package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFilesToUploadRefuses has a build leave what would fail only once the tag is out, and would use up the version.
func TestFilesToUploadRefuses(t *testing.T) {
	t.Parallel()

	for says, leave := range map[string]func(folder string) error{
		"left no file":       func(string) error { return nil },
		"dist, which is a f": func(folder string) error { return os.Mkdir(filepath.Join(folder, "dist"), 0o700) },
		"shop, which is a l": func(folder string) error { return os.Symlink("/bin/sh", filepath.Join(folder, "shop")) },
		"shop, which is emp": func(folder string) error { return os.WriteFile(filepath.Join(folder, "shop"), nil, 0o600) },
		"shop#1, which has ": func(folder string) error { return os.WriteFile(filepath.Join(folder, "shop#1"), []byte("x"), 0o600) },
	} {
		folder := t.TempDir()
		if err := leave(folder); err != nil {
			t.Fatal(err)
		}

		if files, err := filesToUpload(folder); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("filesToUpload = %q, %v, want an error with %q", files, err, says)
		}
	}
}

func TestGitHubRepo(t *testing.T) {
	t.Parallel()

	for remote, want := range map[string]string{
		"git@github.com:ada/shop.git":             "ada/shop",
		"https://github.com/ada/shop":             "ada/shop",
		"https://ada:secret@github.com/ada/s.git": "ada/s",
		"ssh://git@ssh.github.com:443/ada/shop.x": "ada/shop.x",
		"git@github-work:ada/shop.git":            "",
		"/srv/github.com/ada/shop.git":            "",
	} {
		if got := gitHubRepo(remote); got != want {
			t.Errorf("gitHubRepo(%q) = %q, want %q", remote, got, want)
		}
	}
}
