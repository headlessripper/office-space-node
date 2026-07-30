package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"
)

const (
	heartbeatInterval = 6 * time.Hour
	gracePeriod       = 72 * time.Hour
	heartbeatTimeout  = 15 * time.Second
)

type heartbeatResponse struct {
	Valid         bool   `json:"valid"`
	Plan          string `json:"plan"`
	Action        string `json:"action"`
	Reason        string `json:"reason"`
	LatestVersion string `json:"latestVersion"`
	ReleasesAPI   string `json:"releasesAPI"`
	UpdateURL     string `json:"updateURL"`
}

// runHeartbeat ticks every 6 hours and calls POST /api/nodes/heartbeat.
// If the API returns action:"shutdown", or if the API is unreachable for longer
// than the 72-hour grace period, onShutdown() is called to trigger a graceful stop.
// In air-gapped mode, only the local license expiry is checked - no API call is made.
func runHeartbeat(ctx context.Context, cfg *Config, nodeId string, startTime time.Time, onShutdown func()) {
	if cfg.LicenseFile != "" {
		runAirgappedHeartbeat(ctx, cfg, nodeId, onShutdown)
		return
	}

	var lastSuccess time.Time
	tick := func() {
		resp, err := callHeartbeat(cfg, nodeId, startTime)
		if err != nil {
			elapsed := time.Since(lastSuccess)
			if !lastSuccess.IsZero() && elapsed > gracePeriod {
				log.Printf("[heartbeat] API unreachable for %v (grace period exceeded) - shutting down", elapsed.Round(time.Second))
				onShutdown()
				return
			}
			log.Printf("[heartbeat] API unreachable (%v), grace period remaining: %v",
				err, (gracePeriod - elapsed).Round(time.Second))
			return
		}

		lastSuccess = time.Now()

		if !resp.Valid {
			log.Printf("[heartbeat] subscription lapsed - action=%s reason=%s", resp.Action, resp.Reason)
			onShutdown()
			return
		}
		log.Printf("[heartbeat] ok - plan=%s latestVersion=%s", resp.Plan, resp.LatestVersion)

		// Trigger self-update check in the background if a newer version is
		// available. Skipped when updates are managed externally (Enclave Node
		// Space ships its own bundled node and updates it via the app).
		if cfg.DisableUpdate {
			if resp.LatestVersion != "" && isNewerVersion(resp.LatestVersion, cfg.Version) {
				log.Printf("[update] newer version %s available but self-update is disabled (managed externally)", resp.LatestVersion)
			}
		} else if resp.LatestVersion != "" && resp.ReleasesAPI != "" {
			go checkAndUpdate(cfg, resp.LatestVersion, resp.ReleasesAPI)
		}
	}

	// Run immediately on startup, then on interval.
	tick()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tick()
		}
	}
}

// runAirgappedHeartbeat checks the license expiry locally every 6 hours.
// No network calls are made in air-gapped mode.
func runAirgappedHeartbeat(ctx context.Context, cfg *Config, nodeId string, onShutdown func()) {
	lic, err := resolveLicense(cfg, nodeId)
	if err != nil {
		log.Printf("[heartbeat/airgapped] license error: %v - shutting down", err)
		onShutdown()
		return
	}

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !lic.ExpiresAt.IsZero() && time.Now().After(lic.ExpiresAt) {
				log.Printf("[heartbeat/airgapped] license expired at %s - shutting down", lic.ExpiresAt.Format(time.RFC3339))
				onShutdown()
				return
			}
			log.Printf("[heartbeat/airgapped] license valid, expires %s", lic.ExpiresAt.Format(time.RFC3339))
		}
	}
}

func callHeartbeat(cfg *Config, nodeId string, startTime time.Time) (*heartbeatResponse, error) {
	uptimeSeconds := int64(time.Since(startTime).Seconds())
	body, _ := json.Marshal(map[string]interface{}{
		"nodeId":        nodeId,
		"uptimeSeconds": uptimeSeconds,
		"version":       cfg.Version,
	})

	req, err := http.NewRequest(http.MethodPost, cfg.APIURL+"/api/nodes/heartbeat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Org-Key", cfg.OrgKey)

	client := &http.Client{Timeout: heartbeatTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	var hbResp heartbeatResponse
	if err := json.Unmarshal(raw, &hbResp); err != nil {
		return nil, err
	}
	return &hbResp, nil
}

// deregisterNode calls POST /api/nodes/deregister on shutdown (best-effort, no retry).
func deregisterNode(cfg *Config, nodeId string) {
	body, _ := json.Marshal(map[string]string{"nodeId": nodeId})
	req, err := http.NewRequest(http.MethodPost, cfg.APIURL+"/api/nodes/deregister", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Org-Key", cfg.OrgKey)

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[deregister] failed: %v", err)
		return
	}
	defer resp.Body.Close()
	log.Printf("[deregister] node deregistered (HTTP %d)", resp.StatusCode)
}
