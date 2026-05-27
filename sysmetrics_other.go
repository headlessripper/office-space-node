//go:build !linux

package main

// getCPUPercent is not implemented on non-Linux platforms.
// Nodes running on macOS or Windows will not report CPU metrics.
func getCPUPercent() *float64 { return nil }

// getMemMB is not implemented on non-Linux platforms.
// Nodes running on macOS or Windows will not report memory metrics.
func getMemMB() *int64 { return nil }
