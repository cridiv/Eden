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

const mergeUsage = "usage: eden merge <a> <b> --into <name> [--dry-run] [--resolve <id>=a|b|base] [--machine <name>]"

// runMerge plans and applies a merge of two forks into a new fork.
func runMerge(args []string) error {
	if wantsHelp(args) {
		fmt.Println(mergeUsage)
		return nil
	}

	var positional []string
	into := ""
	dryRun := false
	proxyRef := ""
	var resolutions []shared.ConflictResolution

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
			dryRun = true
		case arg == "--into":
			value, err := takeValue("--into", &i)
			if err != nil {
				return err
			}
			into = value
		case strings.HasPrefix(arg, "--into="):
			into = strings.TrimPrefix(arg, "--into=")
		case arg == "--resolve":
			value, err := takeValue("--resolve", &i)
			if err != nil {
				return err
			}
			choice, err := parseResolution(value)
			if err != nil {
				return err
			}
			resolutions = append(resolutions, choice)
		case strings.HasPrefix(arg, "--resolve="):
			choice, err := parseResolution(strings.TrimPrefix(arg, "--resolve="))
			if err != nil {
				return err
			}
			resolutions = append(resolutions, choice)
		case arg == "--machine":
			value, err := takeValue("--machine", &i)
			if err != nil {
				return err
			}
			proxyRef = value
		case strings.HasPrefix(arg, "--machine="):
			proxyRef = strings.TrimPrefix(arg, "--machine=")
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("merge: unknown flag %q\n%s", arg, mergeUsage)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) != 2 || into == "" {
		return fmt.Errorf(mergeUsage)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	vx, err := virtax.NewFromEnv()
	if err != nil {
		return err
	}
	defer vx.Close()

	forkA, err := resolveMachineID(ctx, vx, positional[0])
	if err != nil {
		return err
	}
	forkB, err := resolveMachineID(ctx, vx, positional[1])
	if err != nil {
		return err
	}
	proxy := forkA
	if proxyRef != "" {
		proxy, err = resolveMachineID(ctx, vx, proxyRef)
		if err != nil {
			return err
		}
	}

	var plan shared.MergePlan
	if err := callSessiond(ctx, vx, proxy, sessiondpb.Sessiond_MergePlan_FullMethodName, shared.MergePlanRequest{
		ForkA:       forkA,
		ForkB:       forkB,
		Resolutions: resolutions,
	}, &plan); err != nil {
		return err
	}

	fmt.Printf("base checkpoint %s\n", plan.BaseCheckpointID)
	fmt.Printf("actions: %d\n", len(plan.Actions))
	for _, action := range plan.Actions {
		fmt.Printf("\t%s  %s\n", action.Kind, action.Target)
	}
	if len(plan.Conflicts) == 0 {
		fmt.Println("conflicts: none")
	} else {
		fmt.Println("conflicts:")
		printConflicts(plan.Conflicts)
	}
	if len(plan.MigrationsInOrder) > 0 {
		fmt.Println("migrations in order:")
		for _, migration := range plan.MigrationsInOrder {
			fmt.Printf("\t%s\n", migration.Path)
		}
	}
	if len(plan.ServicesToRestart) > 0 {
		fmt.Println("services to restart:")
		for _, service := range plan.ServicesToRestart {
			fmt.Printf("\t%s\n", service)
		}
	}
	if len(plan.Untracked) > 0 {
		fmt.Println("untracked:")
		for _, item := range plan.Untracked {
			fmt.Printf("\t%s  %s  %s\n", item.Kind, item.Target, item.Detail)
		}
	}

	if dryRun {
		return nil
	}
	if len(plan.Conflicts) > 0 {
		return fmt.Errorf("merge: %d conflict(s) remain; resolve with --resolve <id>=a|b|base", len(plan.Conflicts))
	}
	return fmt.Errorf("merge: applying into %q is not implemented yet (apply/run-tests are next)", into)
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
