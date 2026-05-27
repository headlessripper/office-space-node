package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// setupManagement registers all management endpoints on mux.
// The management server runs on a separate port (default 47826) and is intended
// for internal monitoring — it should NOT be exposed to the public internet.
func setupManagement(mux *http.ServeMux, relay Relay, nodeId string, cfg *Config) {
	startTime := time.Now()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]interface{}{
			"ok":     true,
			"nodeId": nodeId,
			"mode":   cfg.Mode,
		})
	})

	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]interface{}{
			"nodeId":           nodeId,
			"mode":             cfg.Mode,
			"version":          cfg.Version,
			"host":             cfg.Host,
			"port":             cfg.Port,
			"uptimeSeconds":    int64(time.Since(startTime).Seconds()),
			"connectedDevices": relay.ConnectedCount(),
		})
	})

	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, relay.Connections())
	})
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, fmt.Sprintf("json: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}
