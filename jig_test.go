package main

import (
	_ "embed"
	"testing"

	"golang.org/x/mod/zip"
)

// TestFetch fails on a file that go get refuses, such as one whose name holds a quote. A project then cannot
// require the release that holds the file.
func TestFetch(t *testing.T) {
	if _, err := zip.CheckDir("."); err != nil {
		t.Errorf("go get would refuse this module: %v. Rename each file that the error names.", err)
	}
}

// TestLegibleIsOneText fails where jig's own sessions run another /legible than jig init gives to a project. jig check
// would take a file without the first line of jig's for a skill of the project's own.
func TestLegibleIsOneText(t *testing.T) {
	t.Parallel()

	if ownLegible != sharedLegible {
		t.Error("the skill in .claude/skills/legible is not internal/setup/files/legible.md. Put the text that you want in " +
			"that file, delete the skill, and run go tool jig init.")
	}
}

var (
	//go:embed .claude/skills/legible/SKILL.md
	ownLegible string

	//go:embed internal/setup/files/legible.md
	sharedLegible string
)
