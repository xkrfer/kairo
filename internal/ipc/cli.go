package ipc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const (
	// ExitOK is returned after a whitelisted action is sent successfully.
	ExitOK = 0
	// ExitUsage is returned for invalid arguments or rejected actions/URLs.
	ExitUsage = 2
	// ExitNoInstance is returned when no running Kairo IPC instance is reachable.
	ExitNoInstance = 3
)

var kairoURLPattern = regexp.MustCompile(`(?i)^kairo://([a-z0-9-]+)$`)

// ParseActionURL strictly parses kairo://<action> and validates the whitelist.
func ParseActionURL(raw string) (string, error) {
	if raw == "" || len(raw) > 256 {
		return "", errors.New("automation: invalid url")
	}
	match := kairoURLPattern.FindStringSubmatch(raw)
	if match == nil {
		return "", errors.New("automation: invalid url")
	}
	action := match[1]
	if !IsAllowedAction(action) {
		return "", errors.New("automation: unknown action")
	}
	return action, nil
}

// ParseOpenURL handles Launch Services events, which may originate from a web
// page. Only explicit local invocations may consume a selection or clipboard.
func ParseOpenURL(raw string) (string, error) {
	action, err := ParseActionURL(raw)
	if err != nil {
		return "", err
	}
	switch action {
	case "grab-translate", "pin-clipboard":
		return "", errors.New("automation: local action only")
	}
	return action, nil
}

// ParseCLIArgs resolves --action <name> and --url kairo://<action> arguments.
// handled is false when no automation arguments were supplied.
func ParseCLIArgs(args []string) (action string, handled bool, err error) {
	var actionVal, urlVal string
	var hasAction, hasURL, extra bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--action" || strings.HasPrefix(arg, "--action="):
			if hasAction || hasURL {
				return "", true, errors.New("automation: conflicting arguments")
			}
			hasAction = true
			if arg == "--action" {
				if i+1 >= len(args) {
					return "", true, errors.New("automation: missing action")
				}
				i++
				actionVal = args[i]
			} else {
				actionVal = strings.TrimPrefix(arg, "--action=")
			}
		case arg == "--url" || strings.HasPrefix(arg, "--url="):
			if hasAction || hasURL {
				return "", true, errors.New("automation: conflicting arguments")
			}
			hasURL = true
			if arg == "--url" {
				if i+1 >= len(args) {
					return "", true, errors.New("automation: missing url")
				}
				i++
				urlVal = args[i]
			} else {
				urlVal = strings.TrimPrefix(arg, "--url=")
			}
		case strings.HasPrefix(strings.ToLower(arg), "kairo://") && !hasAction && !hasURL:
			hasURL = true
			urlVal = arg
		default:
			extra = true
		}
	}
	if !hasAction && !hasURL {
		return "", false, nil
	}
	if extra {
		return "", true, errors.New("automation: invalid argument")
	}
	if hasAction && hasURL {
		return "", true, errors.New("automation: conflicting arguments")
	}
	if hasAction {
		if !IsAllowedAction(actionVal) {
			return "", true, errors.New("automation: unknown action")
		}
		return actionVal, true, nil
	}
	resolved, err := ParseActionURL(urlVal)
	if err != nil {
		return "", true, err
	}
	return resolved, true, nil
}

// RunCLIWithSocket handles CLI arguments using socketPath as the IPC endpoint.
func RunCLIWithSocket(args []string, socketPath string, stderr io.Writer) (handled bool, code int) {
	action, handled, err := ParseCLIArgs(args)
	if !handled {
		return false, 0
	}
	if stderr == nil {
		stderr = io.Discard
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err.Error())
		return true, ExitUsage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := Send(ctx, socketPath, action); err != nil {
		if strings.Contains(err.Error(), "unknown action") {
			_, _ = fmt.Fprintln(stderr, "automation: unknown action")
			return true, ExitUsage
		}
		_, _ = fmt.Fprintln(stderr, "automation: instance unavailable")
		return true, ExitNoInstance
	}
	return true, ExitOK
}

// RunCLI handles CLI arguments using the default socket path.
func RunCLI(args []string, stderr io.Writer) (handled bool, code int) {
	action, handled, err := ParseCLIArgs(args)
	if !handled {
		return false, 0
	}
	if err != nil {
		if stderr != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
		}
		return true, ExitUsage
	}
	_ = action
	path, pathErr := DefaultSocketPath()
	if pathErr != nil {
		if stderr != nil {
			_, _ = fmt.Fprintln(stderr, "automation: instance unavailable")
		}
		return true, ExitNoInstance
	}
	return RunCLIWithSocket(args, path, stderr)
}
