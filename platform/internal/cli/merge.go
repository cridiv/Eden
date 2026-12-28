package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	sessiondpb "eden/platform/internal/sessiond/pb"
	"eden/shared"
)

const mergeUsage = "usage: eden merge <a> <b> --into <name> [--dry-run] [--resolve <id>=a|b|base] [--machine <name>]"

type mergeOptions struct {
	RefA        string
	RefB        string
	Into        string
	DryRun      bool
	ProxyRef    string
	Resolutions []shared.ConflictResolution
}

// runMerge plans and applies a merge of two forks into a new fork.
func runMerge(args []string) error {
	if wantsHelp(args) {
		fmt.Println(mergeUsage)
		return nil
	}
	opts, err := parseMergeArgs(args)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	vx, err := openVirtax()
	if err != nil {
		return err
	}
	defer vx.Close()
	return mergeFlow(ctx, vx, opts, os.Stdout)
}

func parseMergeArgs(args []string) (mergeOptions, error) {
	var (
		opts       mergeOptions
		positional []string
	)
	takeValue := func(flag string, i *int) (string, error) {
		if *i+1 >= len(args) {
			return "", fmt.Errorf("merge: %s needs a value\n%s", flag, mergeUsage)
		}
		*i = *i + 1
		return args[*i], nil
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--dry-run":
			opts.DryRun = true
		case arg == "--into":
			value, err := takeValue("--into", &i)
			if err != nil {
				return mergeOptions{}, err
			}
			opts.Into = value
		case strings.HasPrefix(arg, "--into="):
			opts.Into = strings.TrimPrefix(arg, "--into=")
		case arg == "--resolve":
			value, err := takeValue("--resolve", &i)
			if err != nil {
				return mergeOptions{}, err
			}
			choice, err := parseResolution(value)
			if err != nil {
				return mergeOptions{}, err
			}
			opts.Resolutions = append(opts.Resolutions, choice)
		case strings.HasPrefix(arg, "--resolve="):
			choice, err := parseResolution(strings.TrimPrefix(arg, "--resolve="))
			if err != nil {
				return mergeOptions{}, err
			}
			opts.Resolutions = append(opts.Resolutions, choice)
		case arg == "--machine":
			value, err := takeValue("--machine", &i)
			if err != nil {
				return mergeOptions{}, err
			}
			opts.ProxyRef = value
		case strings.HasPrefix(arg, "--machine="):
			opts.ProxyRef = strings.TrimPrefix(arg, "--machine=")
		case strings.HasPrefix(arg, "-"):
			return mergeOptions{}, fmt.Errorf("merge: unknown flag %q\n%s", arg, mergeUsage)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) != 2 || opts.Into == "" {
		return mergeOptions{}, fmt.Errorf(mergeUsage)
	}
	opts.RefA, opts.RefB = positional[0], positional[1]
	return opts, nil
}

// mergeFlow plans a merge of two forks, then applies the plan to a new fork of
// the base checkpoint, runs tests, and seals a checkpoint on success. A fork
// that fails to apply or pass tests is kept so it can be inspected.
func mergeFlow(ctx context.Context, vx vxClient, opts mergeOptions, out io.Writer) error {
	forkA, err := resolveMachineID(ctx, vx, opts.RefA)
	if err != nil {
		return err
	}
	forkB, err := resolveMachineID(ctx, vx, opts.RefB)
	if err != nil {
		return err
	}
	proxy := forkA
	if opts.ProxyRef != "" {
		proxy, err = resolveMachineID(ctx, vx, opts.ProxyRef)
		if err != nil {
			return err
		}
	}

	var plan shared.MergePlan
	if err := callSessiond(ctx, vx, proxy, sessiondpb.Sessiond_MergePlan_FullMethodName, shared.MergePlanRequest{
		ForkA:       forkA,
		ForkB:       forkB,
		Resolutions: opts.Resolutions,
	}, &plan); err != nil {
		return err
	}
	printMergePlan(out, plan)

	if opts.DryRun {
		return nil
	}
	if len(plan.Conflicts) > 0 {
		return fmt.Errorf("merge: %d conflict(s) remain; resolve with --resolve <id>=a|b|base", len(plan.Conflicts))
	}
	if plan.BaseCheckpointID == "" {
		return fmt.Errorf("merge: plan has no base checkpoint")
	}

	var cpResp shared.SessionCheckpointResponse
	if err := callSessiond(ctx, vx, proxy, sessiondpb.Sessiond_Checkpoint_FullMethodName, shared.SessionCheckpointRequest{
		CheckpointID: plan.BaseCheckpointID,
	}, &cpResp); err != nil {
		return err
	}
	basePoint := cpResp.Checkpoint.PointID
	if basePoint == "" {
		return fmt.Errorf("merge: base checkpoint %s has no Virtax point", plan.BaseCheckpointID)
	}

	forkID, err := vx.Fork(ctx, basePoint, opts.Into)
	if err != nil {
		return fmt.Errorf("merge: fork from base checkpoint %s (%s): %w", plan.BaseCheckpointID, basePoint, err)
	}
	fmt.Fprintf(out, "forked %s as %s\n", opts.Into, forkID)

	var applyResp shared.SessionApplyResponse
	if err := callSessiond(ctx, vx, forkID, sessiondpb.Sessiond_Apply_FullMethodName, shared.SessionApplyRequest{Plan: plan}, &applyResp); err != nil {
		return fmt.Errorf("merge: apply on fork %s (kept for inspection): %w", forkID, err)
	}
	if !applyResp.Applied {
		return fmt.Errorf("merge: apply failed on fork %s (kept for inspection): %s", forkID, applyResp.Error)
	}

	var testsResp shared.SessionRunTestsResponse
	if err := callSessiond(ctx, vx, forkID, sessiondpb.Sessiond_RunTests_FullMethodName, shared.SessionRunTestsRequest{}, &testsResp); err != nil {
		return fmt.Errorf("merge: run tests on fork %s (kept for inspection): %w", forkID, err)
	}
	if testsResp.Status != shared.TestPassed {
		fmt.Fprint(out, testsResp.Output)
		return fmt.Errorf("merge: tests %s on fork %s (kept for inspection)", testsResp.Status, forkID)
	}

	why := fmt.Sprintf("merge %s and %s into %s", opts.RefA, opts.RefB, opts.Into)
	if _, err := captureAndSealMachine(ctx, vx, forkID, why, "merge", out); err != nil {
		return fmt.Errorf("merge: checkpoint on fork %s (kept for inspection): %w", forkID, err)
	}
	fmt.Fprintf(out, "merged %s and %s into %s (%s)\n", opts.RefA, opts.RefB, opts.Into, forkID)
	return nil
}

func printMergePlan(out io.Writer, plan shared.MergePlan) {
	fmt.Fprintf(out, "base checkpoint %s\n", plan.BaseCheckpointID)
	fmt.Fprintf(out, "actions: %d\n", len(plan.Actions))
	for _, action := range plan.Actions {
		fmt.Fprintf(out, "\t%s  %s\n", action.Kind, action.Target)
	}
	if len(plan.Conflicts) == 0 {
		fmt.Fprintln(out, "conflicts: none")
	} else {
		fmt.Fprintln(out, "conflicts:")
		printConflicts(out, plan.Conflicts)
	}
	if len(plan.MigrationsInOrder) > 0 {
		fmt.Fprintln(out, "migrations in order:")
		for _, migration := range plan.MigrationsInOrder {
			fmt.Fprintf(out, "\t%s\n", migration.Path)
		}
	}
	if len(plan.ServicesToRestart) > 0 {
		fmt.Fprintln(out, "services to restart:")
		for _, service := range plan.ServicesToRestart {
			fmt.Fprintf(out, "\t%s\n", service)
		}
	}
	if len(plan.Untracked) > 0 {
		fmt.Fprintln(out, "untracked:")
		for _, item := range plan.Untracked {
			fmt.Fprintf(out, "\t%s  %s  %s\n", item.Kind, item.Target, item.Detail)
		}
	}
}

func parseResolution(value string) (shared.ConflictResolution, error) {
	idx := strings.LastIndex(value, "=")
	if idx <= 0 || idx == len(value)-1 {
		return shared.ConflictResolution{}, fmt.Errorf("merge: --resolve wants <conflict-id>=a|b|base")
	}
	choice := value[idx+1:]
	if choice != "a" && choice != "b" && choice != "base" {
		return shared.ConflictResolution{}, fmt.Errorf("merge: resolution choice %q must be a, b or base", choice)
	}
	return shared.ConflictResolution{ConflictID: value[:idx], Choice: choice}, nil
}
