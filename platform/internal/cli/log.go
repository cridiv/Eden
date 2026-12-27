package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	sessiondpb "eden/platform/internal/sessiond/pb"
	"eden/platform/internal/virtax"
	"eden/shared"
)

const logUsage = "usage: eden log <machine> [--oneline] [--json]"

// runLog prints the checkpoints of a machine, read through sessiond.
func runLog(args []string) error {
	if wantsHelp(args) {
		fmt.Println(logUsage)
		return nil
	}

	var machine string
	oneline, asJSON := false, false
	for _, arg := range args {
		switch {
		case arg == "--oneline":
			oneline = true
		case arg == "--json":
			asJSON = true
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("log: unknown flag %q\n%s", arg, logUsage)
		default:
			if machine != "" {
				return fmt.Errorf(logUsage)
			}
			machine = arg
		}
	}
	if machine == "" {
		return fmt.Errorf(logUsage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	vx, err := virtax.NewFromEnv()
	if err != nil {
		return err
	}
	defer vx.Close()

	machineID, err := resolveMachineID(ctx, vx, machine)
	if err != nil {
		return err
	}
	var resp shared.SessionHistoryResponse
	if err := callSessiond(ctx, vx, machineID, sessiondpb.Sessiond_History_FullMethodName, shared.SessionHistoryRequest{
		MachineID: machineID,
	}, &resp); err != nil {
		return err
	}

	if asJSON {
		data, err := json.MarshalIndent(resp, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
		return nil
	}
	if len(resp.Checkpoints) == 0 {
		fmt.Printf("no history for %s\n", machineID)
		return nil
	}
	for _, cp := range resp.Checkpoints {
		state := "complete"
		if !cp.Complete {
			state = "incomplete"
		}
		if oneline {
			fmt.Printf("%s  %s  commit=%s  point=%s\n", cp.ID, state, cp.CommitID, cp.PointID)
			continue
		}
		fmt.Printf("%s  %s  commit=%s  point=%s  %s\n",
			cp.CreatedAt.Format(time.RFC3339), cp.ID, cp.CommitID, cp.PointID, state)
	}
	return nil
}
