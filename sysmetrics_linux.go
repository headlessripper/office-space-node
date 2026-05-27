//go:build linux

package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// getCPUPercent returns the percentage of CPU time that was non-idle over a
// 200 ms sampling window, or nil if /proc/stat is unavailable.
func getCPUPercent() *float64 {
	sample := func() (idle, total uint64) {
		f, err := os.Open("/proc/stat")
		if err != nil {
			return 0, 0
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "cpu ") {
				continue
			}
			fields := strings.Fields(line)
			var vals [10]uint64
			for i := 1; i < len(fields) && i-1 < 10; i++ {
				vals[i-1], _ = strconv.ParseUint(fields[i], 10, 64)
			}
			// Fields: user nice system idle iowait irq softirq steal guest guest_nice
			idle  = vals[3] + vals[4] // idle + iowait
			for _, v := range vals {
				total += v
			}
			return
		}
		return 0, 0
	}

	idle1, total1 := sample()
	time.Sleep(200 * time.Millisecond)
	idle2, total2 := sample()

	totalDiff := float64(total2 - total1)
	if totalDiff == 0 {
		return nil
	}
	idleDiff := float64(idle2 - idle1)
	pct := (1.0 - idleDiff/totalDiff) * 100.0
	return &pct
}

// getMemMB returns the amount of used memory in megabytes, or nil if
// /proc/meminfo is unavailable.
func getMemMB() *int64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return nil
	}
	defer f.Close()

	var total, available int64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line   := sc.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, _ := strconv.ParseInt(fields[1], 10, 64)
		switch strings.TrimRight(fields[0], ":") {
		case "MemTotal":
			total = val
		case "MemAvailable":
			available = val
		}
	}
	if total == 0 {
		return nil
	}
	used := (total - available) / 1024 // kB → MB
	return &used
}
