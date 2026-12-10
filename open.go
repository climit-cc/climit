package climit

import (
	"fmt"
	"os/exec"
	"runtime"
)

func OpenBrowser(link string) error {
	return launchSessionBrowser(runtime.GOOS, link)
}

func launchSessionBrowser(platform, link string) error {
	var command string
	switch platform {
	case "linux":
		command = "xdg-open"
	case "darwin":
		command = "open"
	default:
		return fmt.Errorf("browser opening is unsupported on %s", platform)
	}
	// Run inside a Tea command, without a shell or terminal output.
	return exec.Command(command, link).Run()
}
