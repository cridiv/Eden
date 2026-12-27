package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	sessiondpb "eden/platform/internal/sessiond/pb"
	"eden/platform/internal/virtax"
	"eden/shared"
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
	vx, err := virtax.NewFromEnv()
	if err != nil {
		return err
	}
	defer vx.Close()

	refA, refB := positional[0], positional[1]
	aID, aIsMachine := resolveIfMachine(ctx, vx, refA)
	if aIsMachine {
		refA = aID
	}
	bID, bIsMachine := resolveIfMachine(ctx, vx, refB)
	if bIsMachine {
		refB = bID
	}

	proxy := ""
	if proxyRef != "" {
		proxy, err = resolveMachineID(ctx, vx, proxyRef)
		if err != nil {
			return err
		}
	} else if aIsMachine {
		proxy = refA
	} else if bIsMachine {
		proxy = refB
	} else {
		return fmt.Errorf("diff: pass a running machine as one ref or --machine <name>")
	}

	var resp shared.DiffResponse
	if err := callSessiond(ctx, vx, proxy, sessiondpb.Sessiond_Diff_FullMethodName, shared.DiffRequest{
		A: refA,
		B: refB,
	}, &resp); err != nil {
		return err
	}

	if stat {
		fmt.Printf("base %s\n", resp.BaseCheckpointID)
		fmt.Printf("A: %s\n", changeCounts(resp.OnlyA))
		fmt.Printf("B: %s\n", changeCounts(resp.OnlyB))
		fmt.Printf("conflicts: %d\n", len(resp.Conflicts))
		return nil
	}

	fmt.Printf("base checkpoint %s\n", resp.BaseCheckpointID)
	fmt.Printf("only %s:\n", positional[0])
	printChangeLines(resp.OnlyA)
	fmt.Printf("only %s:\n", positional[1])
	printChangeLines(resp.OnlyB)
	if len(resp.Conflicts) == 0 {
		fmt.Println("conflicts: none")
	} else {
		fmt.Println("conflicts:")
		printConflicts(resp.Conflicts)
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
