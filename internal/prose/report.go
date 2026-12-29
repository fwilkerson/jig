package prose

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ReportVariable names the variable that has package capture report what it saved. jig test sets it to the path of the
// module that it tests.
const ReportVariable = "JIG_CAPTURE"

// FilesPackage is what go names the package of a run that names files, such as go test cart_test.go.
const FilesPackage = "command-line-arguments"

// Reports gathers the captures that the tests of one package reported.
type Reports struct {
	// Package is the import path of the package. A test may also print what the tests of another package report, such
	// as those that it runs with go test, and Reports leaves that out.
	Package string
	// Captures holds the content of each capture by its path from the directory of the package.
	Captures map[string][]byte

	parts map[string][]string // by the id of the report
}

// Cut removes a line of [Report] from the end of line, a whole line that the tests printed, and returns the rest, which
// is what the tests would print without it. Once it has seen each line of a report of r.Package, r.Captures holds the
// capture.
func (r *Reports) Cut(line string) string {
	found := reportLine.FindStringSubmatchIndex(line)
	if found == nil {
		return line
	}

	group := func(n int) string { return line[found[2*n]:found[2*n+1]] }
	r.add(group(1), group(2), group(3), group(4))

	rest := line[:found[0]]
	if strings.TrimSpace(rest) == "" {
		return "" // a test that prints the output of another one, as with t.Log, indents the report
	}

	return rest
}

// Report returns the lines with which a test tells jig its capture. pkg is the import path of its package, test its
// name, and body the content of the file.
//
// The text is encoded, since go test -json drops some characters, such as the escape character of a colour.
func Report(pkg, test string, body []byte) []string {
	// A write of 512 bytes to a pipe is never mixed with what another file or process writes to it.
	const most = 512 - len("jig-capture 0123456789abcdef 99999/99999 \n")

	message := fmt.Appendf(nil, "%s\n%s\n%s", pkg, test, body)
	id := sha256.Sum256(message)
	text := base64.StdEncoding.EncodeToString(message)
	parts := (len(text) + most - 1) / most

	var lines []string
	for part := range slices.Chunk([]byte(text), most) {
		lines = append(lines, fmt.Sprintf("jig-capture %x %d/%d %s\n", id[:8], len(lines)+1, parts, part))
	}

	return lines
}

var reportLine = regexp.MustCompile(`jig-capture ([0-9a-f]{16}) (\d+)/(\d+) ([\w+/=]+)\n$`)

// add keeps a part of a report, and the capture once all parts are there. The lines of tests that run in parallel can
// be mixed.
func (r *Reports) add(id, part, of, text string) {
	if r.parts == nil {
		r.parts = map[string][]string{}
	}

	if part == "1" {
		delete(r.parts, id) // drop a report that was never finished
	}

	r.parts[id] = append(r.parts[id], text)
	if n, err := strconv.Atoi(of); err != nil || len(r.parts[id]) != n {
		return
	}

	message, err := base64.StdEncoding.DecodeString(strings.Join(r.parts[id], ""))

	delete(r.parts, id)

	fields := strings.SplitN(string(message), "\n", 3)
	if err != nil || len(fields) != 3 || fields[0] != r.Package {
		return
	}

	if r.Captures == nil {
		r.Captures = map[string][]byte{}
	}

	r.Captures[CaptureFile(fields[1])] = []byte(fields[2])
}
