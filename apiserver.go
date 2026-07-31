package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// apiDeps bundles everything the Enclave Node Space web API needs. It is the
// single control surface the UI uses to observe and drive the node.
type apiDeps struct {
	cfg       *Config
	nodeId    string
	lic       *LicenseInfo
	relay     Relay
	startTime time.Time
	logs      *LogBuffer
	metrics   *MetricsCollector
	analytics *Analytics
	store     *WorkflowStore
	engine    *WorkflowEngine
	restart   func()
}

// registerAPI mounts the full /api/* surface (with CORS) onto the given mux.
func registerAPI(mux *http.ServeMux, d *apiDeps) {
	api := http.NewServeMux()

	// Observability
	api.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeAPIJSON(w, 200, map[string]any{"ok": true, "nodeId": d.nodeId, "mode": d.cfg.Mode})
	})

	api.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		writeAPIJSON(w, 200, d.statusPayload())
	})

	api.HandleFunc("GET /api/metrics", func(w http.ResponseWriter, r *http.Request) {
		writeAPIJSON(w, 200, map[string]any{
			"latest":  d.metrics.Latest(),
			"history": d.metrics.History(),
		})
	})

	api.HandleFunc("GET /api/analytics", func(w http.ResponseWriter, r *http.Request) {
		writeAPIJSON(w, 200, d.analytics.Snapshot())
	})

	api.HandleFunc("GET /api/connections", func(w http.ResponseWriter, r *http.Request) {
		conns := d.relay.Connections()
		if conns == nil {
			conns = []ConnectionInfo{}
		}
		writeAPIJSON(w, 200, conns)
	})

	api.HandleFunc("POST /api/connections/{id}/kick", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		id := r.PathValue("id")
		if d.relay.Kick(id) {
			writeAPIJSON(w, 200, map[string]any{"ok": true})
		} else {
			writeAPIJSON(w, 404, map[string]any{"error": "device not connected"})
		}
	})

	// Logs
	api.HandleFunc("GET /api/logs", func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit == 0 {
			limit = 300
		}
		writeAPIJSON(w, 200, d.logs.Recent(limit))
	})

	api.HandleFunc("GET /api/logs/stream", d.handleLogStream)

	// Config & control
	api.HandleFunc("GET /api/config", func(w http.ResponseWriter, r *http.Request) {
		writeAPIJSON(w, 200, d.configPayload())
	})

	api.HandleFunc("PUT /api/config", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		var in configPayloadShape
		if err := readBody(r, &in); err != nil {
			writeAPIJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		d.applyConfigPayload(in)
		if err := saveConfigFile(d.cfg); err != nil {
			writeAPIJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeAPIJSON(w, 200, map[string]any{"ok": true, "restartRequired": true, "config": d.configPayload()})
	})

	api.HandleFunc("POST /api/control/restart", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		writeAPIJSON(w, 200, map[string]any{"ok": true, "restarting": true})
		if d.restart != nil {
			go func() { time.Sleep(400 * time.Millisecond); d.restart() }()
		}
	})

	// Services CRUD
	api.HandleFunc("GET /api/services", func(w http.ResponseWriter, r *http.Request) {
		writeAPIJSON(w, 200, d.store.ListServices())
	})
	api.HandleFunc("POST /api/services", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		var in Service
		if err := readBody(r, &in); err != nil {
			writeAPIJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		in.ID = ""
		writeAPIJSON(w, 201, d.store.SaveService(&in))
	})
	api.HandleFunc("GET /api/services/{id}", func(w http.ResponseWriter, r *http.Request) {
		if v, ok := d.store.GetService(r.PathValue("id")); ok {
			writeAPIJSON(w, 200, v)
		} else {
			writeAPIJSON(w, 404, map[string]any{"error": "not found"})
		}
	})
	api.HandleFunc("PUT /api/services/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		var in Service
		if err := readBody(r, &in); err != nil {
			writeAPIJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		in.ID = r.PathValue("id")
		writeAPIJSON(w, 200, d.store.SaveService(&in))
	})
	api.HandleFunc("DELETE /api/services/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		if d.store.DeleteService(r.PathValue("id")) {
			writeAPIJSON(w, 200, map[string]any{"ok": true})
		} else {
			writeAPIJSON(w, 404, map[string]any{"error": "not found"})
		}
	})

	// Workflows CRUD + run
	api.HandleFunc("GET /api/workflows", func(w http.ResponseWriter, r *http.Request) {
		writeAPIJSON(w, 200, d.store.ListWorkflows())
	})
	api.HandleFunc("POST /api/workflows", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		var in Workflow
		if err := readBody(r, &in); err != nil {
			writeAPIJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		in.ID = ""
		writeAPIJSON(w, 201, d.store.SaveWorkflow(&in))
	})
	api.HandleFunc("GET /api/workflows/{id}", func(w http.ResponseWriter, r *http.Request) {
		if v, ok := d.store.GetWorkflow(r.PathValue("id")); ok {
			writeAPIJSON(w, 200, v)
		} else {
			writeAPIJSON(w, 404, map[string]any{"error": "not found"})
		}
	})
	api.HandleFunc("PUT /api/workflows/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		var in Workflow
		if err := readBody(r, &in); err != nil {
			writeAPIJSON(w, 400, map[string]any{"error": err.Error()})
			return
		}
		in.ID = r.PathValue("id")
		writeAPIJSON(w, 200, d.store.SaveWorkflow(&in))
	})
	api.HandleFunc("DELETE /api/workflows/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		if d.store.DeleteWorkflow(r.PathValue("id")) {
			writeAPIJSON(w, 200, map[string]any{"ok": true})
		} else {
			writeAPIJSON(w, 404, map[string]any{"error": "not found"})
		}
	})
	api.HandleFunc("POST /api/workflows/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		if !d.requireAdmin(w, r) {
			return
		}
		wf, ok := d.store.GetWorkflow(r.PathValue("id"))
		if !ok {
			writeAPIJSON(w, 404, map[string]any{"error": "not found"})
			return
		}
		var payload map[string]any
		_ = readBody(r, &payload)
		run := d.engine.Run(wf, "manual", map[string]any{"data": payload})
		writeAPIJSON(w, 200, run)
	})

	// Runs
	api.HandleFunc("GET /api/runs", func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit == 0 {
			limit = 50
		}
		writeAPIJSON(w, 200, d.store.ListRuns(r.URL.Query().Get("workflowId"), limit))
	})

	// Inbound webhooks (workflow triggers)
	api.HandleFunc("POST /api/hooks/{path}", func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = readBody(r, &payload)
		n := d.engine.RunByWebhook(r.PathValue("path"), payload)
		writeAPIJSON(w, 200, map[string]any{"ok": true, "triggered": n})
	})

	mux.Handle("/api/", corsMiddleware(api))
}

// Payload builders

func (d *apiDeps) statusPayload() map[string]any {
	m := d.metrics.Latest()
	return map[string]any{
		"nodeId":           d.nodeId,
		"mode":             d.cfg.Mode,
		"version":          d.cfg.Version,
		"host":             d.cfg.Host,
		"port":             d.cfg.Port,
		"mgmtPort":         d.cfg.MgmtPort,
		"uptimeSeconds":    int64(time.Since(d.startTime).Seconds()),
		"connectedDevices": d.relay.ConnectedCount(),
		"orgName":          d.lic.OrgName,
		"plan":             d.lic.Plan,
		"licenseMode":      string(d.lic.Mode),
		"startedAt":        d.startTime.UnixMilli(),
		"cpuPercent":       m.CPUPercent,
		"memMB":            m.MemMB,
		"memTotalMB":       m.MemTotalMB,
		"goroutines":       m.Goroutines,
	}
}

// configPayloadShape is the JSON contract shared with the UI's Settings screen.
type configPayloadShape struct {
	OrgKey      string `json:"orgKey"`
	AdminKey    string `json:"adminKey"`
	Mode        string `json:"mode"`
	PrimaryURL  string `json:"primaryUrl"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	MgmtPort    int    `json:"mgmtPort"`
	APIURL      string `json:"apiUrl"`
	LicenseFile string `json:"licenseFile"`
	NodeIDFile  string `json:"nodeIdFile"`
}

func (d *apiDeps) configPayload() configPayloadShape {
	return configPayloadShape{
		OrgKey:      d.cfg.OrgKey,
		AdminKey:    d.cfg.AdminKey,
		Mode:        d.cfg.Mode,
		PrimaryURL:  d.cfg.PrimaryURL,
		Host:        d.cfg.Host,
		Port:        d.cfg.Port,
		MgmtPort:    d.cfg.MgmtPort,
		APIURL:      d.cfg.APIURL,
		LicenseFile: d.cfg.LicenseFile,
		NodeIDFile:  d.cfg.NodeIDFile,
	}
}

func (d *apiDeps) applyConfigPayload(in configPayloadShape) {
	d.cfg.OrgKey = in.OrgKey
	d.cfg.AdminKey = in.AdminKey
	if in.Mode != "" {
		d.cfg.Mode = in.Mode
	}
	d.cfg.PrimaryURL = in.PrimaryURL
	d.cfg.Host = in.Host
	if in.Port != 0 {
		d.cfg.Port = in.Port
	}
	if in.MgmtPort != 0 {
		d.cfg.MgmtPort = in.MgmtPort
	}
	if in.APIURL != "" {
		d.cfg.APIURL = in.APIURL
	}
	d.cfg.LicenseFile = in.LicenseFile
	if in.NodeIDFile != "" {
		d.cfg.NodeIDFile = in.NodeIDFile
	}
}

// SSE log stream

func (d *apiDeps) handleLogStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeAPIJSON(w, 500, map[string]any{"error": "streaming unsupported"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// Backfill recent lines first.
	for _, e := range d.logs.Recent(100) {
		writeSSE(w, e)
	}
	flusher.Flush()

	ch, cancel := d.logs.Subscribe()
	defer cancel()

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case e := <-ch:
			writeSSE(w, e)
			flusher.Flush()
		case <-keepalive.C:
			fmt.Fprint(w, ": keepalive\n\n")
			flusher.Flush()
		}
	}
}

func writeSSE(w http.ResponseWriter, e LogEntry) {
	b, _ := json.Marshal(e)
	fmt.Fprintf(w, "data: %s\n\n", b)
}

// Middleware & helpers

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Admin-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (d *apiDeps) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if d.cfg.AdminKey == "" {
		return true // no admin key configured, open (private port)
	}
	if r.Header.Get("X-Admin-Key") == d.cfg.AdminKey {
		return true
	}
	writeAPIJSON(w, 403, map[string]any{"error": "admin key required"})
	return false
}

func writeAPIJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readBody(r *http.Request, out any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return nil
	}
	return json.Unmarshal(b, out)
}
