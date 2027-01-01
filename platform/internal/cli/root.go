// Package cli implements the eden command line interface.
package cli

import (
	"fmt"
	"runtime/debug"
)

// Version is overridden at release build time via -ldflags.
var Version = "dev"

func versionString() string {
	if Version != "" && Version != "dev" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

const rootUsage = `usage: eden <command> [args]

commands:
  status <machine>                           show pending changes and checkpoint state
  commit <machine> -m <why>                  record pending changes as a commit
  checkpoint <machine> -m <why>              capture a Virtax point with a history entry
  fork <point|cp_id> <name> [--machine <proxy>]  fork a machine from a point or checkpoint
  log <machine> [--oneline] [--json]         show checkpoint history
  diff <a> <b> [--stat] [--machine <name>]   compare two forks
  merge <a> <b> --into <name> [--dry-run] [--ignore-untracked]
                                             merge two forks into a new fork
  version                                    print the eden CLI version
`

// Run dispatches an eden subcommand.
func Run(args []string) error {
	if len(args) == 0 {
		fmt.Print(rootUsage)
		return nil
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Print(rootUsage)
		return nil
	case "version", "-v", "--version":
		fmt.Printf("eden %s\n", versionString())
		return nil
	case "status":
		return runStatus(args[1:])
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
		return fmt.Errorf("unknown command %q\n\n%s", args[0], rootUsage)
	}
}

func wantsHelp(args []string) bool {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return true
		}
	}
	return false
}
