//go:build !windows

package update

import (
	"os"
	"syscall"
)

// restartProcess replaces the current process image with exe (same pid,
// same terminal); the new binary serves from here on.
func restartProcess(exe string) error {
	return syscall.Exec(exe, os.Args, os.Environ())
}
