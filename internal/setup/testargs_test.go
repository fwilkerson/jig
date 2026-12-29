package setup

import (
	"strings"
	"testing"
)

func TestReadTestArgs(t *testing.T) {
	t.Parallel()

	for args, want := range map[string]testArgs{
		"./store":                       {packages: true},
		"-run TestCart -count=1 .":      {packages: true},
		"-run TestCart":                 {showsPassed: true},
		"-v ./store":                    {packages: true, verbose: true, showsPassed: true},
		"-bench . -v=false ./store":     {packages: true, showsPassed: true},
		"-test.list . ./store":          {packages: true, showsPassed: true},
		"-json ./store":                 {packages: true, json: true},
		"--fuzz=. ./store":              {packages: true, fuzz: true, showsPassed: true},
		"-custom ./store":               {showsPassed: true},
		"./store -custom value -v":      {packages: true, verbose: true, showsPassed: true},
		"./store -custom=value name -v": {packages: true},
		"./store -args -v":              {packages: true},
		"./store -args -h":              {packages: true, showsPassed: true},
		"cart/a_test.go cart/b_test.go": {packages: true, filesDir: "cart"},
	} {
		if got := readTestArgs(strings.Fields(args)); got != want {
			t.Errorf("go test %s is read as %+v, want %+v", args, got, want)
		}
	}
}
