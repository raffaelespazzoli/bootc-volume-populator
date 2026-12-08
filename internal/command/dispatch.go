// Package command dispatches one binary into controller, reset and verify roles.
// Flag selection happens before any Kubernetes client or token is created.
package command

import "strings"

// Dispatch selects a role from an explicit subcommand or a legacy argument shape.
// Reset stays on --mode, verify stays on its read-only flags, and every other
// flag set remains the controller. Helpers never share the controller flag set.
func Dispatch(args []string) (string, []string) {
	if len(args) == 0 {
		return "controller", args
	}
	switch args[0] {
	case "controller", "reset", "verify":
		return args[0], args[1:]
	}
	if !strings.HasPrefix(args[0], "-") {
		return "", nil
	}
	for _, arg := range args {
		name := arg
		if strings.HasPrefix(name, "--") {
			name = name[2:]
		} else if strings.HasPrefix(name, "-") {
			name = name[1:]
		}
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			name = name[:eq]
		}
		switch name {
		case "mode":
			return "reset", args
		case "scratch", "expectation", "appliance-expectation", "output-mode", "output-bytes", "result":
			// appliance-expectation remains recognized only so retired flag shapes fail closed in verify.
			return "verify", args
		}
	}
	return "controller", args
}
