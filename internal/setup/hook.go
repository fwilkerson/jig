package setup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Hook fixes the staged files, adds the fixes to the commit and to the index, and stops the commit at what no tool can
// fix. git runs it through lefthook before each commit.
//
// lefthook puts away the changes that are not staged while a hook runs, and puts them back by line number. So Hook
// stops the commit, and leaves each file as it was, where it would have to fix a file that is only partly staged.
func Hook(out io.Writer) error {
	p, err := open(out)
	if err != nil {
		return err
	}

	unstaged, err := p.takeUnstaged()
	if err != nil {
		return err
	}

	staged, err := p.output("git", "diff", "--cached", "--name-only", "--no-renames", "--diff-filter=ACM", "-z")
	if err != nil {
		return err
	}

	s := p.pick(split(staged))
	siblings := p.readSiblings(s)
	files := slices.Concat(s.goFiles, s.markdown)

	before := p.read(files)
	if err := p.fix(s); err != nil {
		// A fixer may have changed a partly staged file before another one failed.
		return errors.Join(err, p.write(before), p.write(siblings))
	}

	if err := p.write(siblings); err != nil {
		return err
	}

	after := p.read(files)

	var changed, blocked []string

	for _, name := range files {
		if before[name] == after[name] {
			continue
		}

		changed = append(changed, name)
		if slices.Contains(unstaged, name) {
			blocked = append(blocked, name)
		}
	}

	if len(blocked) > 0 {
		if err := p.write(before); err != nil {
			return err
		}

		for _, name := range blocked {
			p.printf("%s: jig has to fix this file, but only a part of its changes is staged, and the fix could move "+
				"the rest to the wrong place.\n", name)
		}

		p.printf("Nothing changed. Run go tool jig fix %s, stage what you want again, and commit.\n",
			strings.Join(blocked, " "))

		return ErrFound
	}

	if len(changed) > 0 {
		if err := p.stage(changed); err != nil {
			return err
		}
	}

	linted, err := p.lintsFiles(s.packages, s.goFiles)
	if err != nil {
		return err
	}

	if !p.rumdl("check", s.markdown) || !p.sorted(s.goFiles) || !linted {
		p.printf("jig: there is no commit. Fix by hand what is above, stage it, and commit again.\n")
		return ErrFound
	}

	return nil
}

// stage adds files to the commit that git is making, and to the index that git keeps after it.
func (p project) stage(files []string) error {
	add := append([]string{"--literal-pathspecs", "add", "--"}, files...) // a name such as [id].md is no pattern
	if _, err := p.output("git", add...); err != nil {
		return err
	}

	// For git commit with the names of files, the hook sees an index for this commit alone. The one that git keeps
	// waits in index.lock beside it. git puts that in place after the commit, or deletes it if there is none.
	index := os.Getenv("GIT_INDEX_FILE")
	if !strings.HasPrefix(filepath.Base(index), "next-index-") {
		return nil
	}

	kept := p.path(filepath.Join(filepath.Dir(index), "index.lock"))
	// If the developer ran git commit with a GIT_INDEX_FILE of their own, the lock is beside that file. git add would
	// then create an index.lock here, which blocks git.
	if _, err := os.Stat(kept); err != nil {
		return fmt.Errorf("fixed %s, but could not stage that for after the commit. "+
			"Run the same git commit again: %w", strings.Join(files, ", "), err)
	}

	cmd := p.command("git", add...)
	cmd.Env = append(cmd.Environ(), "GIT_INDEX_FILE="+kept)
	_, err := output(cmd)

	return err
}

// takeUnstaged returns the files that have changes which are not staged. The setup step in jig's lefthook.yml lists
// them for each commit, and takeUnstaged deletes that list, so that no later commit goes by it. Without the list, Hook
// could move such a change, so that is an error.
func (p project) takeUnstaged() ([]string, error) {
	dir, err := p.output("git", "rev-parse", "--git-dir")
	if err != nil {
		return nil, err
	}

	list := p.path(filepath.Join(strings.TrimSpace(dir), "jig-unstaged"))

	names, err := os.ReadFile(list)
	if err != nil {
		return nil, fmt.Errorf("the setup step of %s has not run. Commit with git, which runs it through lefthook: %w",
			lefthookConfig, err)
	}

	return split(string(names)), os.Remove(list)
}

// split returns the file names in what git prints with -z, a NUL after each.
func split(names string) []string {
	return slices.DeleteFunc(strings.Split(names, "\x00"), func(s string) bool { return s == "" })
}
