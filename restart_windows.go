//go:build windows

package main

import (
	"log"
	"os"
	"os/exec"
)

// doRestart spawns the updated binary as a new process, then exits the current
// process. On Windows, syscall.Exec is not available, so this is the cleanest
// way to replace the running binary.
func doRestart(exe string) {
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin  = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		log.Printf("[update] failed to start updated process: %v — continuing on current binary", err)
		return
	}
	log.Printf("[update] updated process started (PID %d) — exiting old process", cmd.Process.Pid)
	os.Exit(0)
}
