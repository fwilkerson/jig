package main

import (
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
