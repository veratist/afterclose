//go:build windows

package update

import (
	"os"
	"os/exec"
)

// restartProcess spawns the new binary with the same args/env and exits
// the old one; Windows cannot exec in place.
func restartProcess(exe string) error {
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
