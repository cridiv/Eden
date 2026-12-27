package cli

import (
	"context"
	"fmt"
	"time"

	sessiondpb "eden/platform/internal/sessiond/pb"
	"eden/platform/internal/virtax"
	"eden/shared"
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

	vx, err := virtax.NewFromEnv()
	if err != nil {
		return err
	}
	defer vx.Close()

	machineID, err := resolveMachineID(ctx, vx, machine)
	if err != nil {
		return err
	}
	pointName := fmt.Sprintf("eden-%s-%d", label, time.Now().Unix())
	point, err := vx.CapturePoint(ctx, machineID, pointName)
	if err != nil {
		return err
	}

	var resp shared.SessionSealResponse
	if err := callSessiond(ctx, vx, machineID, sessiondpb.Sessiond_Seal_FullMethodName, shared.SessionSealRequest{
		PointID: point.GetId(),
		Why:     why,
	}, &resp); err != nil {
		return err
	}
	fmt.Printf("checkpoint %s\ncommit     %s\npoint      %s\n",
		resp.Checkpoint.ID, resp.Checkpoint.CommitID, resp.Checkpoint.PointID)
	return nil
}
