// Package jig_test holds this repository to its own repotest checks, and to go get's rules for a module's files.
package jig_test

import (
	"testing"

	"golang.org/x/mod/zip"

	"github.com/fwilkerson/jig/repotest"
)

// TestFetch fails on a file that go get refuses, such as one whose name holds a quote. A project then cannot
// require the release that holds the file.
func TestFetch(t *testing.T) {
	if _, err := zip.CheckDir("."); err != nil {
		t.Errorf("go get would refuse this module: %v. Rename each file that the error names.", err)
	}
}

func TestShown(t *testing.T) { repotest.Shown(t, nil) }
func TestStyle(t *testing.T) { repotest.Style(t) }
