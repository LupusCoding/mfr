package main

import (
	"os/exec"
	"runtime"
)

// openURL asks the desktop to open url in the default browser. It
// starts the helper and returns immediately: waiting for the browser
// process (Run) would block the bridge call until the user closes
// the browser.
func openURL(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
