package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	sessiondpb "eden/platform/internal/sessiond/pb"
	"eden/platform/internal/virtax"
)

const sessiondService = "virtax-sessiond"

// callSessiond invokes one eden.sessiond.Sessiond method through Virtax's
// Inside/Call, JSON-encoding req and resp.
func callSessiond(ctx context.Context, vx *virtax.Client, machineID, method string, req, resp any) error {
	var payload []byte
	if req != nil {
		var err error
		payload, err = json.Marshal(req)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
	}
	envelope, err := proto.Marshal(&sessiondpb.Envelope{Json: payload})
	if err != nil {
		return fmt.Errorf("encode envelope: %w", err)
	}
	answer, err := vx.CallGuest(ctx, machineID, sessiondService, method, envelope)
	if err != nil {
		return fmt.Errorf("call sessiond %s: %w", method, err)
	}
	var out sessiondpb.Envelope
	if err := proto.Unmarshal(answer, &out); err != nil {
		return fmt.Errorf("decode envelope: %w", err)
	}
	if resp != nil {
		if err := json.Unmarshal(out.GetJson(), resp); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

func resolveMachineID(ctx context.Context, vx *virtax.Client, nameOrID string) (string, error) {
	machine, err := vx.ResolveMachine(ctx, nameOrID)
	if err != nil {
		return "", err
	}
	return machine.GetId(), nil
}

// resolveIfMachine returns the machine id when ref names a machine, else ref
// unchanged and ok=false (for checkpoint or point references).
func resolveIfMachine(ctx context.Context, vx *virtax.Client, ref string) (string, bool) {
	machine, err := vx.ResolveMachine(ctx, ref)
	if err == nil && machine.GetId() != "" {
		return machine.GetId(), true
	}
	return ref, false
}

// parseMessageArgs extracts positional arguments and the -m/--message/--why value.
func parseMessageArgs(args []string) (positional []string, why string, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-m", "--message", "--why":
			if i+1 >= len(args) {
				return nil, "", fmt.Errorf("%s needs a value", arg)
			}
			why = args[i+1]
			i++
		default:
			if strings.HasPrefix(arg, "-") {
				return nil, "", fmt.Errorf("unknown flag %q", arg)
			}
			positional = append(positional, arg)
		}
	}
	return positional, why, nil
}
