package strategy

import (
	"os/exec"
	"strings"
)

type ServerRunner interface {
	BuildCommand(javaPath string, serverDir string, ram int, customArgs string) (*exec.Cmd, error)
}

var blockedJVMArgPrefixes = []string{
	"-xbootclasspath",
	"-javaagent",
	"-agentpath",
	"-agentlib",
	"-djava.library.path",
	"-xx:onoutofmemoryerror",
	"-xx:onerror",
}

func FilterJVMArgs(customArgs string) []string {
	if strings.TrimSpace(customArgs) == "" {
		return nil
	}

	fields := splitJVMArgs(customArgs)
	var filtered []string
	for _, arg := range fields {
		if isBlockedJVMArg(arg) {
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered
}

func isBlockedJVMArg(arg string) bool {
	lowerArg := strings.ToLower(strings.TrimSpace(arg))
	for _, prefix := range blockedJVMArgPrefixes {
		if strings.HasPrefix(lowerArg, prefix) {
			return true
		}
	}
	return false
}

func splitJVMArgs(input string) []string {
	var args []string
	var current strings.Builder
	inToken := false
	var quote rune

	for _, r := range input {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inToken = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inToken {
				args = append(args, current.String())
				current.Reset()
				inToken = false
			}
		default:
			current.WriteRune(r)
			inToken = true
		}
	}
	if inToken {
		args = append(args, current.String())
	}
	return args
}
