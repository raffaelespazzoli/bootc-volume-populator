package main

import (
	"os"

	"github.com/redhat-cop/bootc-volume-populator/internal/command"
)

func main() {
	os.Exit(command.RunReset(os.Args[1:]))
}
