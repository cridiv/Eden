// Package cli implements the eden command line interface.
package cli

import (
	"errors"
	"fmt"
)

var errNotImplemented = errors.New("not implemented")

// Run dispatches an eden subcommand.
func Run(args []string) error {
	if len(args) == 0 {
		usage()
		return nil
	}
	switch args[0] {
	case "checkpoint":
		return runCheckpoint(args[1:])
	case "fork":
		return runFork(args[1:])
	case "commit":
		return runCommit(args[1:])
	case "log":
		return runLog(args[1:])
	case "diff":
		return runDiff(args[1:])
	case "merge":
		return runMerge(args[1:])
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func usage() {
	fmt.Println("usage: eden <command> [args]")
	fmt.Println("commands:")
	fmt.Println("  checkpoint <machine> -m <why>   capture a Virtax point with a history entry")
	fmt.Println("  fork <point> <name>             fork a machine from a point")
	fmt.Println("  commit <machine> -m <why>       record the pending changes as a commit")
	fmt.Println("  log <machine>                   list commits and checkpoints")
	fmt.Println("  diff <a> <b>                    compare two forks")
	fmt.Println("  merge <a> <b> --into <machine> [--dry-run]")
}
