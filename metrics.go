package main

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/mem"
)

// MetricSample is one point in the rolling live-metrics history the UI charts.
type MetricSample struct {
	TS         int64   `json:"ts"` // unix millis
	CPUPercent float64 `json:"cpuPercent"`
	MemMB      int64   `json:"memMB"`
	MemTotalMB int64   `json:"memTotalMB"`
	Devices    int     `json:"devices"`
	Goroutines int     `json:"goroutines"`
	// Cumulative relay traffic, so the UI can derive throughput from deltas.
	Bytes     int64 `json:"bytes"`
	Transfers int64 `json:"transfers"`
	Messages  int64 `json:"messages"`
}

// MetricsCollector samples system + relay metrics on an interval and keeps a
// rolling window so the web UI can render live charts with real data.
type MetricsCollector struct {
	mu      sync.RWMutex
	samples []MetricSample
	max     int
	relay   Relay
}

func newMetricsCollector(relay Relay, max int) *MetricsCollector {
	return &MetricsCollector{
		samples: make([]MetricSample, 0, max),
		max:     max,
		relay:   relay,
	}
}

func (m *MetricsCollector) run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	m.sample() // seed one immediately
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.sample()
		}
	}
}

func (m *MetricsCollector) sample() {
	s := MetricSample{
		TS:         time.Now().UnixMilli(),
		Devices:    m.relay.ConnectedCount(),
		Goroutines: runtime.NumGoroutine(),
	}
	// CPU: system-wide percent over a short window.
	if pcts, err := cpu.Percent(150*time.Millisecond, false); err == nil && len(pcts) > 0 {
		s.CPUPercent = round2(pcts[0])
	}
	if vm, err := mem.VirtualMemory(); err == nil && vm != nil {
		s.MemMB = int64(vm.Used / (1024 * 1024))
		s.MemTotalMB = int64(vm.Total / (1024 * 1024))
	}
	if analyticsStore != nil {
		s.Bytes, s.Transfers, s.Messages = analyticsStore.Totals()
	}

	m.mu.Lock()
	if len(m.samples) >= m.max {
		copy(m.samples, m.samples[1:])
		m.samples[len(m.samples)-1] = s
	} else {
		m.samples = append(m.samples, s)
	}
	m.mu.Unlock()
}

// Latest returns the most recent sample (zero value if none yet).
func (m *MetricsCollector) Latest() MetricSample {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.samples) == 0 {
		return MetricSample{TS: time.Now().UnixMilli()}
	}
	return m.samples[len(m.samples)-1]
}

// History returns a copy of the rolling window (oldest first).
func (m *MetricsCollector) History() []MetricSample {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]MetricSample, len(m.samples))
	copy(out, m.samples)
	return out
}

func round2(f float64) float64 {
	return float64(int(f*100+0.5)) / 100
}
