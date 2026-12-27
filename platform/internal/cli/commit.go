package cli

import "fmt"

const commitUsage = "usage: eden commit <machine> -m <why>"

// runCommit records the pending changes on a machine as a commit paired with
// a captured point and checkpoint.
func runCommit(args []string) error {
	if wantsHelp(args) {
		fmt.Println(commitUsage)
		return nil
	}
	positional, why, err := parseMessageArgs(args)
	if err != nil {
		return err
	}
	if len(positional) != 1 || why == "" {
		return fmt.Errorf(commitUsage)
	}
	return captureAndSeal(positional[0], why, "commit")
}
