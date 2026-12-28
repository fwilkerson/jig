package setup

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Style says for whom a command such as [Check] prints. The zero Style is for an agent, which reads as little as it
// can: one line if all is well, or else only what failed.
type Style struct {
	// Person has a line for each check as it ends, and groups the problems by check.
	Person bool
	// Color adds colour to what a person reads.
	Color bool
}

// Problems shows a person what a failed check or step printed, below its name.
func (s Style) Problems(name, printed string) string {
	text := place.ReplaceAllString(printed, "$1"+s.paint(cyan, "$2"))
	text = regexp.MustCompile(`(?m)^(.)`).ReplaceAllString(text, "  $1")

	return "\n" + s.paint(bold, name) + "\n" + text
}

// StatusLine returns the line that tells a person whether a check or a step passed, and how long it took. width is that
// of the longest name.
func (s Style) StatusLine(name string, passed bool, took time.Duration, width int) string {
	mark := s.paint(green, "✓")
	if !passed {
		mark = s.paint(red, "✗")
	}

	return fmt.Sprintf("%s %-*s  %s\n", mark, width, name, s.paint(faint, fmt.Sprintf("%.1fs", took.Seconds())))
}

// The colours of a terminal, by the number in its escape code.
const (
	bold  = 1
	faint = 2
	red   = 31
	green = 32
	cyan  = 36
)

// place matches the file and line of a problem at the start of a line, as each tool prints it.
var place = regexp.MustCompile(`(?m)^(\s*)([^\s:]+\.\w+:\d+(?::\d+)?)`)

// check is one of the checks that Check runs. Since they run at the same time, passes gets a copy of the project whose
// out takes only what this check prints. advice is what to do about the problems that it found, where what it prints
// does not say.
type check struct {
	name   string
	passes func(project) (passed bool, advice string)
}

type result struct {
	check

	passed  bool
	advice  string
	printed []byte
	took    time.Duration
}

func (s Style) paint(color int, text string) string {
	if !s.Color {
		return text
	}

	return fmt.Sprintf("\x1b[%dm%s\x1b[0m", color, text)
}

// report runs checks and prints how they went, in style. What jig itself has to say of a failure goes to stderr.
func (p project) report(checks []check, stderr io.Writer, style Style) error {
	width := 0
	for _, c := range checks {
		width = max(width, len(c.name))
	}

	results := p.runTogether(checks, func(r result) {
		if style.Person {
			p.printf("%s", style.StatusLine(r.name, r.passed, r.took, width))
		}
	})

	var failed, advice []string

	for _, r := range results {
		if r.passed {
			continue
		}

		failed = append(failed, r.name)
		if r.advice != "" && !slices.Contains(advice, r.advice) {
			advice = append(advice, r.advice)
		}

		if style.Person {
			p.printf("%s", style.Problems(r.name, string(r.printed)))
		} else {
			p.printf("%s", r.printed)
		}
	}

	if len(failed) == 0 {
		if !style.Person {
			p.printf("jig: all passed.\n")
		}

		return nil
	}

	if !style.Person {
		advice = append(advice, fmt.Sprintf("jig: these found a problem: %s.", strings.Join(failed, ", ")))
	}

	if len(advice) > 0 {
		_, _ = fmt.Fprintf(stderr, "\n%s\n", strings.Join(advice, "\n"))
	}

	return ErrFound
}

// runTogether runs checks at the same time, and returns their results in the order of checks. It calls ended as each of
// them ends, with one call at a time.
func (p project) runTogether(checks []check, ended func(result)) []result {
	results := make([]result, len(checks))

	var (
		running sync.WaitGroup
		mu      sync.Mutex
	)

	for i, c := range checks {
		running.Go(func() {
			var printed bytes.Buffer

			own := p
			own.out = &printed

			start := time.Now()
			passed, advice := c.passes(own)
			results[i] = result{c, passed, advice, printed.Bytes(), time.Since(start)}

			mu.Lock()
			defer mu.Unlock()

			ended(results[i])
		})
	}

	running.Wait()

	return results
}
