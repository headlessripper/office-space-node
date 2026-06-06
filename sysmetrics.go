package main

import (
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
)

// Cross-platform system metrics via gopsutil (pure Go, no cgo). Works on
// Linux, Windows, and macOS, so the dashboard shows CPU + memory for every
// node regardless of host OS. Both functions return nil on error so telemetry
// silently omits the field rather than reporting a wrong value.

// getCPUPercent returns the system-wide non-idle CPU usage percentage sampled
// over a 200 ms window, or nil if it can't be read.
func getCPUPercent() *float64 {
	pcts, err := cpu.Percent(200*time.Millisecond, false)
	if err != nil || len(pcts) == 0 {
		return nil
	}
	v := pcts[0]
	return &v
}

// getMemMB returns the amount of used physical memory in megabytes, or nil if
// it can't be read.
func getMemMB() *int64 {
	vm, err := mem.VirtualMemory()
	if err != nil || vm == nil {
		return nil
	}
	used := int64(vm.Used / (1024 * 1024))
	return &used
}
