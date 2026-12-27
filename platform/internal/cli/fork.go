package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"eden/platform/internal/virtax"
)

const forkUsage = "usage: eden fork <point> <name>"

// runFork creates a new machine fork from a Virtax point.
func runFork(args []string) error {
	if wantsHelp(args) {
		fmt.Println(forkUsage)
		return nil
	}
	if len(args) != 2 {
		return fmt.Errorf(forkUsage)
	}
	pointID, name := args[0], args[1]
	if strings.HasPrefix(pointID, "cp_") {
		return fmt.Errorf("fork: pass the Virtax point id (pnt_...); checkpoint id lookup is not wired yet")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	vx, err := virtax.NewFromEnv()
	if err != nil {
		return err
	}
	defer vx.Close()

	id, err := vx.Fork(ctx, pointID, name)
	if err != nil {
		return err
	}
	fmt.Printf("forked %s\n", id)
	return nil
}
