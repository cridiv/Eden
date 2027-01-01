package main

import (
	"log"
	"os"

	"github.com/cridiv/Eden/platform/internal/sessiond"
)

func main() {
	if err := sessiond.Run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
