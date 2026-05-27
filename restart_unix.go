//go:build !windows

package main

import (
	"log"
	"os"
	"syscall"
)

// doRestart replaces the current process image with the updated binary via
// syscall.Exec. The PID remains the same, so systemd / process supervisors
// stay unaware of the restart — they continue to monitor the same PID.
func doRestart(exe string) {
	if err := syscall.Exec(exe, os.Args, os.Environ()); err != nil {
		log.Printf("[update] syscall.Exec failed: %v — continuing on current binary", err)
	}
}
