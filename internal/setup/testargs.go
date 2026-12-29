package setup

import (
	"os"
	"slices"
	"strings"
)

// testSwitches lists the flags of go test that take no value, but for one after an equals sign.
var testSwitches = strings.Fields("a artifacts asan benchmem buildvcs c cover failfast fullpath json linkshared " +
	"modcacherw msan n race short trimpath v work x")

// testFlags lists the flags of go test that take a value.
var testFlags = strings.Fields("C asmflags bench benchtime blockprofile blockprofilerate buildmode compiler count " +
	"covermode coverpkg coverprofile cpu cpuprofile exec fuzz fuzzminimizetime fuzztime gccgoflags gcflags " +
	"installsuffix ldflags list memprofile memprofilerate mod modfile mutexprofile mutexprofilefraction o outputdir " +
	"overlay p parallel pgo pkgdir run shuffle skip tags timeout toolexec trace vet")

// testArgs is what jig has to know of the arguments of go test, to print what go does with them.
type testArgs struct {
	json    bool // the user reads what go prints with -json
	verbose bool
	fuzz    bool
	// showsPassed says that go shows what the tests of a package print where they pass too.
	showsPassed bool
	// namesPackages says that the arguments name packages. If not, go tests the one of the working directory.
	namesPackages bool
}

// goFlags returns the flags that the project or the developer gave go for all its commands. env holds the variables
// that go sees.
func goFlags(env []string) []string {
	set := func(lines []string, name string) (value string) {
		for _, line := range lines {
			if after, ok := strings.CutPrefix(line, name+"="); ok {
				value = after
			}
		}

		return value
	}

	flags := set(env, "GOFLAGS")
	if flags == "" {
		saved, _ := os.ReadFile(set(env, "GOENV")) // by go env -w, and often there is none
		flags = set(strings.Split(string(saved), "\n"), "GOFLAGS")
	}

	return strings.Fields(flags)
}

// readTestArgs reads args as go test does.
func readTestArgs(args []string) testArgs {
	var (
		a testArgs
		// go takes only the first run of names for packages, and none after a flag that it does not know.
		wasNamed, inNames, afterUnknown bool
	)

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}

		if !strings.HasPrefix(arg, "-") || arg == "-" {
			if wasNamed && !inNames {
				if !afterUnknown {
					break // the rest is for the tests
				}

				afterUnknown = false

				continue
			}

			wasNamed, inNames, a.namesPackages = true, true, true

			continue
		}

		inNames, afterUnknown = false, false
		name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")

		if name == "args" {
			a.showsPassed = a.showsPassed || slices.ContainsFunc(args[i+1:], func(arg string) bool {
				return arg == "-h" || arg == "-help" || arg == "--help"
			})

			break
		}

		name = strings.TrimPrefix(name, "test.")

		switch {
		case slices.Contains(testSwitches, name):
			isOn := !slices.Contains([]string{"0", "f", "F", "false", "FALSE", "False"}, value)

			switch name {
			case "json":
				a.json = isOn
			case "v":
				a.verbose = isOn
			}
		case slices.Contains(testFlags, name):
			if !hasValue && i+1 < len(args) {
				i++
				value = args[i]
			}

			a.fuzz = a.fuzz || name == "fuzz" && value != ""
			if name == "list" || name == "bench" || name == "fuzz" {
				a.showsPassed = a.showsPassed || value != ""
			}
		default:
			wasNamed, afterUnknown = true, !hasValue
		}
	}

	a.showsPassed = a.showsPassed || a.verbose || !a.namesPackages

	return a
}

// withoutJSONOff returns args without a flag that turns off the -json that jig adds before them.
func withoutJSONOff(args []string) []string {
	var kept []string

	for i, arg := range args {
		if arg == "-args" || arg == "--args" {
			return append(kept, args[i:]...)
		}

		if name, _, hasValue := strings.Cut(arg, "="); !hasValue || strings.TrimLeft(name, "-") != "json" {
			kept = append(kept, arg)
		}
	}

	return kept
}
