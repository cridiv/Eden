package cli

import (
	"fmt"
	"io"

	"github.com/cridiv/Eden/shared"
)

func changeLines(cs shared.ChangeSet) []string {
	var lines []string
	for _, f := range cs.Files {
		status := "modified"
		switch {
		case f.Before == nil:
			status = "added"
		case f.After == nil:
			status = "deleted"
		}
		lines = append(lines, fmt.Sprintf("%s: %s", status, f.Path))
	}
	for _, p := range cs.Packages {
		lines = append(lines, fmt.Sprintf("package: %s:%s %s", p.Manager, p.Name, versionRange(p.Before, p.After)))
	}
	for _, l := range cs.Lockfiles {
		lines = append(lines, fmt.Sprintf("lockfile: %s", l.Path))
	}
	for _, m := range cs.Database.Migrations {
		lines = append(lines, fmt.Sprintf("migration: %s", m.Path))
	}
	for _, s := range cs.Services {
		lines = append(lines, fmt.Sprintf("service: %s (%s)", s.Name, s.Action))
	}
	return lines
}

func versionRange(before, after *string) string {
	b := "(new)"
	if before != nil {
		b = *before
	}
	a := "(removed)"
	if after != nil {
		a = *after
	}
	return fmt.Sprintf("%s -> %s", b, a)
}

func changeCounts(cs shared.ChangeSet) string {
	return fmt.Sprintf("files=%d packages=%d lockfiles=%d migrations=%d services=%d",
		len(cs.Files), len(cs.Packages), len(cs.Lockfiles), len(cs.Database.Migrations), len(cs.Services))
}

func printConflicts(w io.Writer, conflicts []shared.Conflict) {
	for _, c := range conflicts {
		fmt.Fprintf(w, "\t%s  %s  %s\n", c.ID, c.Kind, c.Target)
	}
}
