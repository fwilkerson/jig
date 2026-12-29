package setup

import (
	"strings"
	"testing"
)

func TestReadTestArgs(t *testing.T) {
	t.Parallel()

	for args, want := range map[string]testArgs{
		"./store":                       {namesPackages: true},
		"-run TestCart -count=1 .":      {namesPackages: true},
		"-run TestCart":                 {showsPassed: true},
		"-v ./store":                    {namesPackages: true, verbose: true, showsPassed: true},
		"-bench . -v=false ./store":     {namesPackages: true, showsPassed: true},
		"-test.list . ./store":          {namesPackages: true, showsPassed: true},
		"-json ./store":                 {namesPackages: true, json: true},
		"--fuzz=. ./store":              {namesPackages: true, fuzz: true, showsPassed: true},
		"-custom ./store":               {showsPassed: true},
		"./store -custom value -v":      {namesPackages: true, verbose: true, showsPassed: true},
		"./store -custom=value name -v": {namesPackages: true},
		"./store -args -v":              {namesPackages: true},
		"./store -args -h":              {namesPackages: true, showsPassed: true},
		"cart/a_test.go cart/b_test.go": {namesPackages: true, filesDir: "cart"},
	} {
		if got := readTestArgs(strings.Fields(args)); got != want {
			t.Errorf("go test %s is read as %+v, want %+v", args, got, want)
		}
	}
}
