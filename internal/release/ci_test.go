package release

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestStartsOnPush(t *testing.T) {
	t.Parallel()

	for on, want := range map[string]trigger{
		"on: push":                                             always,
		"on: [pull_request, push]":                             always,
		"on:\n  push:\n  pull_request:":                        always,
		"on:\n  push:\n    branches: [main]":                   always,
		"on:\n  push:\n    branches: ['**']\n    tags: ['v*']": always,
		"on:\n  push:\n    branches: ['*', '!main']":           never,
		"on:\n  push:\n    branches: ['release/**']":           never,
		"on:\n  push:\n    branches-ignore: [main]":            never,
		"on:\n  push:\n    branches-ignore: [wip]":             always,
		"on:\n  push:\n    tags: ['v*']":                       never, // as a workflow that builds a release has it
		"on:\n  push:\n    paths: ['**.go']":                   maybe,
		"on: {schedule: [{cron: '0 0 * * *'}]}":                never,
		"on: [push":                                            always, // no YAML
	} {
		if got := startsOnPush("name: ci\n" + on + "\njobs: {}\n"); got != want {
			t.Errorf("startsOnPush = %d, want %d for\n%s", got, want, on)
		}
	}
}

// TestWaitTellsALateWorkflowFromNone waits by the clock of a synctest bubble, so it takes no time.
func TestWaitTellsALateWorkflowFromNone(t *testing.T) {
	t.Parallel()

	const passes, runs = "success", ""

	for name, tc := range map[string]struct {
		wanted  workflows
		starts  map[string]time.Duration // when GitHub starts each workflow, which then runs for 10 minutes
		ran     bool
		took    time.Duration
		problem string
	}{
		"one starts late":         {workflows{"ci": always}, map[string]time.Duration{"ci": time.Minute}, true, 11 * time.Minute, ""},
		"the second starts later": {workflows{"ci": always, "lint": always}, map[string]time.Duration{"ci": 0, "lint": 12 * time.Minute}, false, 10 * time.Minute, "did not start lint "},
		"one never starts":        {workflows{"ci": always}, nil, false, startWithin, "did not start ci "},
		"the files start none":    {workflows{"ci": maybe}, nil, false, startWithin, ""},
		"the files start one":     {workflows{"ci": maybe}, map[string]time.Duration{"ci": time.Minute}, true, 11 * time.Minute, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				ran, err := tc.wanted.wait(t.Context(), func(context.Context) ([]run, error) {
					var found []run

					for path, after := range tc.starts {
						switch since := time.Since(start); {
						case since >= after+10*time.Minute:
							found = append(found, run{Path: path, Status: "completed", Conclusion: passes})
						case since >= after:
							found = append(found, run{Path: path, Status: "in_progress", Conclusion: runs})
						}
					}

					return found, nil
				})

				if took := time.Since(start); ran != tc.ran || took != tc.took {
					t.Errorf("wait = %t after %v, want %t after %v", ran, took, tc.ran, tc.took)
				}

				if (err != nil) != (tc.problem != "") || err != nil && !strings.Contains(err.Error(), tc.problem) {
					t.Errorf("wait fails with %v, want %q", err, tc.problem)
				}
			})
		})
	}
}
