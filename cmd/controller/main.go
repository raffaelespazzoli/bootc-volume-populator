package main

import (
	"os"

	"github.com/redhat-cop/bootc-volume-populator/internal/command"
)

func main() {
	command.RunController(os.Args[1:])
}
