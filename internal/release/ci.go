package release

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

const (
	// pollEvery is the time between two looks at GitHub, which allows 5000 an hour.
	pollEvery = 10 * time.Second

	// startWithin is how long GitHub may take to start a workflow. It takes a few seconds on most days.
	startWithin = 5 * time.Minute
)

// trigger says whether a push to main starts a workflow.
type trigger int

const (
	never trigger = iota
	maybe         // GitHub decides by the files that the push changes
	always
)

// run is a run of a workflow, as GitHub describes it.
type run struct {
	Path       string `json:"path"`   // of the workflow's file
	Status     string `json:"status"` // "completed" once it ended
	Conclusion string `json:"conclusion"`
	URL        string `json:"html_url"`
}

// workflows holds the workflows that a push to main may start, by the path of their file.
type workflows map[string]trigger

// wait waits until each workflow has passed, and reports whether any ran. runs returns those that GitHub has, the
// newest first. It fails as soon as one run has failed, or if a workflow does not start.
func (w workflows) wait(ctx context.Context, runs func(context.Context) ([]run, error)) (ran bool, err error) {
	start := time.Now()

	for {
		found, err := runs(ctx)
		if err != nil {
			return false, fmt.Errorf("gh cannot tell how CI went: %w. Put that right. %s", err, again)
		}

		missing := maps.Clone(w)
		maps.DeleteFunc(missing, func(_ string, t trigger) bool { return t != always })

		ended, seen := true, map[string]bool{}

		for _, r := range found {
			path, _, _ := strings.Cut(r.Path, "@")
			if seen[path] {
				continue // an older run of the same workflow
			}

			seen[path] = true
			delete(missing, path)

			if r.Status != "completed" {
				ended = false
			} else if !slices.Contains([]string{"success", "skipped", "neutral"}, r.Conclusion) {
				return false, fmt.Errorf("%s ended with %s: %s. Commit a fix, or have GitHub run it again. %s",
					path, r.Conclusion, r.URL, again)
			}
		}

		late := time.Since(start) >= startWithin
		if ended && len(missing) == 0 && (len(seen) > 0 || late) {
			return len(seen) > 0, nil
		}

		if ended && late {
			return false, fmt.Errorf("GitHub did not start %s within %v. Actions may be off for the repository or "+
				"the workflow, or the commit message skips CI. Put that right. %s",
				strings.Join(slices.Sorted(maps.Keys(missing)), ", "), startWithin, again)
		}

		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(pollEvery):
		}
	}
}

// field returns the value of a key in a YAML mapping, or nil.
func field(n *yaml.Node, key string) *yaml.Node {
	if n = resolved(n); n == nil || n.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}

	return nil
}

// matchesMain reports whether the branch filter of a workflow takes main. The last pattern that matches decides, and
// one that starts with ! takes a branch out.
func matchesMain(patterns []string) bool {
	matches := false

	for _, p := range patterns {
		p, out := strings.CutPrefix(p, "!")
		// The rest of GitHub's patterns, such as ? and [a-z], means the same in a regular expression.
		expr := strings.NewReplacer("**", ".*", "*", "[^/]*", ".", `\.`).Replace(p)

		if ok, err := regexp.MatchString("^(?:"+expr+")$", branch); err == nil && ok {
			matches = !out
		}
	}

	return matches
}

// names returns the names that a YAML node lists: itself, its items or its keys.
func names(n *yaml.Node) []string {
	if n = resolved(n); n == nil {
		return nil
	}

	if n.Kind == yaml.ScalarNode {
		return []string{n.Value}
	}

	var list []string

	for i, c := range n.Content {
		if n.Kind == yaml.SequenceNode || i%2 == 0 {
			list = append(list, resolved(c).Value)
		}
	}

	return list
}

// resolved returns the node that a YAML alias stands for, or n itself.
func resolved(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode {
		return n.Alias
	}

	return n
}

// startsOnPush reads from the text of a workflow whether a push to main starts it.
func startsOnPush(text string) trigger {
	var file struct{ On yaml.Node }
	if err := yaml.Unmarshal([]byte(text), &file); err != nil {
		return always // GitHub has a run fail for such a file
	}

	if !slices.Contains(names(&file.On), "push") {
		return never
	}

	push := field(&file.On, "push")
	branches, ignored := field(push, "branches"), field(push, "branches-ignore")

	switch {
	case branches != nil && !matchesMain(names(branches)),
		ignored != nil && matchesMain(names(ignored)),
		branches == nil && ignored == nil && (field(push, "tags") != nil || field(push, "tags-ignore") != nil):
		return never
	case field(push, "paths") != nil || field(push, "paths-ignore") != nil:
		return maybe
	}

	return always
}
