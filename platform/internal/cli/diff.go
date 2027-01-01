package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	sessiondpb "github.com/cridiv/Eden/platform/internal/sessiond/pb"
	"github.com/cridiv/Eden/shared"
)

const diffUsage = "usage: eden diff <a> <b> [--stat] [--machine <name>]"

// runDiff compares two forks through sessiond, like git diff.
func runDiff(args []string) error {
	if wantsHelp(args) {
		fmt.Println(diffUsage)
		return nil
	}

	var positional []string
	stat := false
	proxyRef := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--stat":
			stat = true
		case arg == "--machine":
			if i+1 >= len(args) {
				return fmt.Errorf("diff: --machine needs a value\n%s", diffUsage)
			}
			proxyRef = args[i+1]
			i++
		case strings.HasPrefix(arg, "--machine="):
			proxyRef = strings.TrimPrefix(arg, "--machine=")
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("diff: unknown flag %q\n%s", arg, diffUsage)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) != 2 {
		return fmt.Errorf(diffUsage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	vx, err := openVirtax()
	if err != nil {
		return err
	}
	defer vx.Close()

	refA, refB := positional[0], positional[1]
	proxyA, proxyB := "", ""
	aID, aIsMachine := resolveIfMachine(ctx, vx, refA)
	if aIsMachine {
		status, err := fetchForkStatus(ctx, vx, aID)
		if err != nil {
			return err
		}
		refA = forkRef(aID, status)
		proxyA = aID
	}
	bID, bIsMachine := resolveIfMachine(ctx, vx, refB)
	if bIsMachine {
		status, err := fetchForkStatus(ctx, vx, bID)
		if err != nil {
			return err
		}
		refB = forkRef(bID, status)
		proxyB = bID
	}

	proxy := ""
	if proxyRef != "" {
		proxy, err = resolveMachineID(ctx, vx, proxyRef)
		if err != nil {
			return err
		}
	} else if proxyA != "" {
		proxy = proxyA
	} else if proxyB != "" {
		proxy = proxyB
	} else {
		return fmt.Errorf("diff: pass a running machine as one ref or --machine <name>")
	}

	var resp shared.SessionDiffResponse
	if err := callSessiond(ctx, vx, proxy, sessiondpb.Sessiond_Diff_FullMethodName, shared.DiffRequest{
		A: refA,
		B: refB,
	}, &resp); err != nil {
		return err
	}
	if resp.Error != "" {
		return fmt.Errorf("diff: %s", resp.Error)
	}
	diff := resp.Diff

	if stat {
		fmt.Printf("base %s\n", diff.BaseCheckpointID)
		fmt.Printf("A: %s\n", changeCounts(diff.OnlyA))
		fmt.Printf("B: %s\n", changeCounts(diff.OnlyB))
		fmt.Printf("conflicts: %d\n", len(diff.Conflicts))
		return nil
	}

	fmt.Printf("base checkpoint %s\n", diff.BaseCheckpointID)
	fmt.Printf("only %s:\n", positional[0])
	printChangeLines(diff.OnlyA)
	fmt.Printf("only %s:\n", positional[1])
	printChangeLines(diff.OnlyB)
	if len(diff.Conflicts) == 0 {
		fmt.Println("conflicts: none")
	} else {
		fmt.Println("conflicts:")
		printConflicts(os.Stdout, diff.Conflicts)
	}
	return nil
}

func printChangeLines(cs shared.ChangeSet) {
	lines := changeLines(cs)
	if len(lines) == 0 {
		fmt.Println("\t(none)")
		return
	}
	for _, line := range lines {
		fmt.Printf("\t%s\n", line)
	}
}
