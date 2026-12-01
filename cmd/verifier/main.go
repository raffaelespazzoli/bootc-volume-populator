package main

import (
	"os"

	"github.com/redhat-cop/bootc-volume-populator/internal/command"
)

func main() {
	os.Exit(command.RunVerify(os.Args[1:]))
}
