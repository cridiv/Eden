package main

import (
	"log"

	"eden/platform/internal/sessiond"
)

func main() {
	if err := sessiond.Run(); err != nil {
		log.Fatal(err)
	}
}
