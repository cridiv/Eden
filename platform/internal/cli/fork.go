package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	sessiondpb "github.com/cridiv/Eden/platform/internal/sessiond/pb"
	"github.com/cridiv/Eden/shared"
)

const forkUsage = "usage: eden fork <point|checkpoint> <name> [--machine <proxy>]"

// runFork creates a new machine fork from a Virtax point or an Eden checkpoint.
func runFork(args []string) error {
	if wantsHelp(args) {
		fmt.Println(forkUsage)
		return nil
	}

	var (
		positional []string
		proxyRef   string
	)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--machine":
			if i+1 >= len(args) {
				return fmt.Errorf("fork: --machine needs a value\n%s", forkUsage)
			}
			proxyRef = args[i+1]
			i++
		case strings.HasPrefix(arg, "--machine="):
			proxyRef = strings.TrimPrefix(arg, "--machine=")
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("fork: unknown flag %q\n%s", arg, forkUsage)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) != 2 {
		return fmt.Errorf(forkUsage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	vx, err := openVirtax()
	if err != nil {
		return err
	}
	defer vx.Close()

	id, err := forkFromRef(ctx, vx, positional[0], proxyRef, positional[1])
	if err != nil {
		return err
	}
	fmt.Printf("forked %s\n", id)
	return nil
}

// forkFromRef forks name from ref. A Virtax point id (pnt_...) is used as is;
// an Eden checkpoint id (cp_...) is resolved to its point through sessiond on
// a running proxy machine.
func forkFromRef(ctx context.Context, vx vxClient, ref, proxyRef, name string) (string, error) {
	pointID := ref
	if strings.HasPrefix(ref, "cp_") {
		if proxyRef == "" {
			return "", fmt.Errorf("fork: resolving checkpoint %s needs a running proxy machine; pass --machine <name>", ref)
		}
		proxy, err := resolveMachineID(ctx, vx, proxyRef)
		if err != nil {
			return "", err
		}
		var resp shared.SessionCheckpointResponse
		if err := callSessiond(ctx, vx, proxy, sessiondpb.Sessiond_Checkpoint_FullMethodName, shared.SessionCheckpointRequest{
			CheckpointID: ref,
		}, &resp); err != nil {
			return "", err
		}
		if resp.Error != "" {
			return "", fmt.Errorf("fork: %s", resp.Error)
		}
		pointID = resp.Checkpoint.PointID
		if pointID == "" {
			return "", fmt.Errorf("fork: checkpoint %s has no Virtax point", ref)
		}
	}
	id, err := vx.Fork(ctx, pointID, name)
	if err != nil {
		return "", err
	}
	return id, nil
}
