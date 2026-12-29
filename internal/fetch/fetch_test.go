// Package fetch has only a test, which opens each file of the checkout. So go runs it again in each other checkout, and
// it stands alone to keep that from the tests of other packages.
package fetch

import (
	"testing"

	"golang.org/x/mod/zip"
)

// TestFetch fails on a file that go get refuses, such as one whose name holds a quote. A project then cannot
// require the release that holds the file.
func TestFetch(t *testing.T) {
	if _, err := zip.CheckDir("../.."); err != nil {
		t.Errorf("go get would refuse this module: %v. Rename each file that the error names.", err)
	}
}
