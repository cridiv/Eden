package cli

import (
	"context"
	"fmt"
	"time"

	sessiondpb "eden/platform/internal/sessiond/pb"
	"eden/platform/internal/virtax"
	"eden/shared"
)

const statusUsage = "usage: eden status <machine>"

// runStatus shows a machine's pending changes and checkpoint state, like git status.
func runStatus(args []string) error {
	if wantsHelp(args) {
		fmt.Println(statusUsage)
		return nil
	}
	if len(args) != 1 {
		return fmt.Errorf(statusUsage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	vx, err := virtax.NewFromEnv()
	if err != nil {
		return err
	}
	defer vx.Close()

	machineID, err := resolveMachineID(ctx, vx, args[0])
	if err != nil {
		return err
	}
	var resp shared.SessionStatusResponse
	if err := callSessiond(ctx, vx, machineID, sessiondpb.Sessiond_Status_FullMethodName, nil, &resp); err != nil {
		return err
	}

	fmt.Printf("On machine %s\n", resp.MachineID)
	if resp.ParentCheckpointID != nil {
		fmt.Printf("Parent checkpoint: %s\n", *resp.ParentCheckpointID)
	} else {
		fmt.Println("Parent checkpoint: (none)")
	}
	if resp.LastCheckpointID != nil {
		fmt.Printf("Last checkpoint: %s\n", *resp.LastCheckpointID)
	} else {
		fmt.Println("Last checkpoint: (none)")
	}

	lines := changeLines(resp.PendingChanges)
	if len(lines) == 0 && len(resp.Untracked) == 0 {
		fmt.Println("\nnothing to commit, working tree clean")
		return nil
	}
	fmt.Println("\nChanges not yet checkpointed:")
	for _, line := range lines {
		fmt.Printf("\t%s\n", line)
	}
	for _, item := range resp.Untracked {
		fmt.Printf("\tuntracked: %s: %s (%s)\n", item.Kind, item.Target, item.Detail)
	}
	return nil
}
