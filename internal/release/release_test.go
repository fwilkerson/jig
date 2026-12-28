package release

import "testing"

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
