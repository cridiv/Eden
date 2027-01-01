package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	sessiondpb "github.com/cridiv/Eden/platform/internal/sessiond/pb"
	"github.com/cridiv/Eden/shared"
)

const logUsage = "usage: eden log <machine> [--oneline] [--json]"

// runLog prints the history of a machine, read through sessiond.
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
	vx, err := openVirtax()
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
	if len(resp.Commits) == 0 && len(resp.Checkpoints) == 0 {
		fmt.Printf("no history for %s\n", machineID)
		return nil
	}
	printLog(os.Stdout, resp, oneline)
	return nil
}

// printLog renders commits newest-first, pairing each commit with the
// checkpoint that recorded it. Checkpoints without a known commit are printed
// after the commits so nothing is hidden.
func printLog(out io.Writer, resp shared.SessionHistoryResponse, oneline bool) {
	checkpointsByCommit := make(map[string]shared.Checkpoint, len(resp.Checkpoints))
	for _, cp := range resp.Checkpoints {
		checkpointsByCommit[cp.CommitID] = cp
	}
	printed := make(map[string]bool, len(resp.Commits))
	for i := len(resp.Commits) - 1; i >= 0; i-- {
		c := resp.Commits[i]
		cp, hasCheckpoint := checkpointsByCommit[c.ID]
		printed[c.ID] = true
		if oneline {
			line := fmt.Sprintf("%s  %s  %s", c.ID, c.Tests, c.Why)
			if hasCheckpoint {
				line += "  point=" + cp.PointID
			}
			fmt.Fprintln(out, line)
			continue
		}
		fmt.Fprintf(out, "%s  commit=%s  tests=%s\n", c.CreatedAt.Format(time.RFC3339), c.ID, c.Tests)
		fmt.Fprintf(out, "\twhy: %s\n", c.Why)
		if hasCheckpoint {
			fmt.Fprintf(out, "\tcheckpoint %s  point=%s  %s\n", cp.ID, cp.PointID, checkpointState(cp))
		}
	}
	for _, cp := range resp.Checkpoints {
		if printed[cp.CommitID] {
			continue
		}
		if oneline {
			fmt.Fprintf(out, "%s  %s  commit=%s  point=%s\n", cp.ID, checkpointState(cp), cp.CommitID, cp.PointID)
			continue
		}
		fmt.Fprintf(out, "%s  %s  commit=%s  point=%s  %s\n",
			cp.CreatedAt.Format(time.RFC3339), cp.ID, cp.CommitID, cp.PointID, checkpointState(cp))
	}
}

func checkpointState(cp shared.Checkpoint) string {
	if cp.Complete {
		return "complete"
	}
	return "incomplete"
}
