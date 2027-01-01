package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	sessiondpb "github.com/cridiv/Eden/platform/internal/sessiond/pb"
	"github.com/cridiv/Eden/shared"
)

const checkpointUsage = "usage: eden checkpoint <machine> -m <why>"

// runCheckpoint captures a Virtax point and seals a checkpoint through sessiond.
func runCheckpoint(args []string) error {
	if wantsHelp(args) {
		fmt.Println(checkpointUsage)
		return nil
	}
	positional, why, err := parseMessageArgs(args)
	if err != nil {
		return err
	}
	if len(positional) != 1 || why == "" {
		return fmt.Errorf(checkpointUsage)
	}
	return captureAndSeal(positional[0], why, "checkpoint")
}

func captureAndSeal(machine, why, label string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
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
	_, err = captureAndSealMachine(ctx, vx, machineID, why, label, os.Stdout)
	return err
}

// captureAndSealMachine captures a Virtax point of machineID and seals it
// through sessiond. It returns the sealed checkpoint and prints its ids.
func captureAndSealMachine(ctx context.Context, vx vxClient, machineID, why, label string, out io.Writer) (shared.Checkpoint, error) {
	pointName := fmt.Sprintf("eden-%s-%d", label, time.Now().Unix())
	pointID, err := vx.CapturePoint(ctx, machineID, pointName)
	if err != nil {
		return shared.Checkpoint{}, err
	}

	var resp shared.SessionSealResponse
	if err := callSessiond(ctx, vx, machineID, sessiondpb.Sessiond_Seal_FullMethodName, shared.SessionSealRequest{
		PointID: pointID,
		Why:     why,
	}, &resp); err != nil {
		return shared.Checkpoint{}, err
	}
	fmt.Fprintf(out, "checkpoint %s\ncommit     %s\npoint      %s\n",
		resp.Checkpoint.ID, resp.Checkpoint.CommitID, resp.Checkpoint.PointID)
	return resp.Checkpoint, nil
}
