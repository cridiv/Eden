package main

import (
	"fmt"
	"os"

	"github.com/cridiv/Eden/platform/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "eden:", err)
		os.Exit(1)
	}
}
