// Command bootc-volume-populator is the only controller, reset and verify image entrypoint.
package main

import (
	"os"

	"github.com/redhat-cop/bootc-volume-populator/internal/command"
)

func main() {
	role, args := command.Dispatch(os.Args[1:])
	switch role {
	case "controller":
		command.RunController(args)
	case "reset":
		os.Exit(command.RunReset(args))
	case "verify":
		os.Exit(command.RunVerify(args))
	default:
		os.Exit(2)
	}
}
