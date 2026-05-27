package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

const telemetryInterval = 60 * time.Second

// runTelemetry pushes live stats to POST /api/nodes/telemetry every 60 seconds.
// Failures are logged and silently skipped — telemetry is non-fatal.
// In air-gapped mode the call is skipped entirely (no Zashiron API reachable).
func runTelemetry(ctx context.Context, cfg *Config, nodeId string, relay Relay, startTime time.Time) {
	if cfg.LicenseFile != "" {
		return // air-gapped — no telemetry push
	}

	ticker := time.NewTicker(telemetryInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pushTelemetry(cfg, nodeId, relay, startTime)
		}
	}
}

func pushTelemetry(cfg *Config, nodeId string, relay Relay, startTime time.Time) {
	payload := map[string]interface{}{
		"nodeId":           nodeId,
		"connectedDevices": relay.ConnectedCount(),
		"uptimeSeconds":    int64(time.Since(startTime).Seconds()),
	}
	// Collect system metrics (Linux only; nil on other platforms).
	if cpu := getCPUPercent(); cpu != nil {
		payload["cpuPercent"] = *cpu
	}
	if mem := getMemMB(); mem != nil {
		payload["memMB"] = *mem
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequest(http.MethodPost, cfg.APIURL+"/api/nodes/telemetry", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Org-Key", cfg.OrgKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[telemetry] push failed: %v", err)
		return
	}
	resp.Body.Close()
}
