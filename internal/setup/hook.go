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

// Hook fixes the staged files, adds the fixes to the commit, and stops the commit at what no tool can fix. git runs it
// through lefthook before each commit.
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
		// For git commit with the names of files, git makes an index that it throws away, so the fixes would be in the
		// commit, and the index would still hold the files without them.
		if strings.HasPrefix(filepath.Base(os.Getenv("GIT_INDEX_FILE")), "next-index-") {
			p.printf("jig fixed %s. Run the same git commit again.\n", strings.Join(changed, ", "))
			return ErrFound
		}

		if _, err := p.output("git", append([]string{"add", "--"}, changed...)...); err != nil {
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
