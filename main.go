package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lmsgprefix)
	log.SetPrefix("")

	// Capture all log output into an in-memory ring buffer so the Enclave Node
	// Space UI can show live logs and export debug bundles, while still writing
	// to stderr as before.
	logBuffer := newLogBuffer(2000)
	log.SetOutput(io.MultiWriter(os.Stderr, logBuffer))

	// Process-wide event bus. Must exist before the hub starts emitting.
	nodeEvents = newEventBus()

	cfg := parseConfig()

	// Load or generate a stable node UUID.
	nodeId, err := loadOrCreateNodeID(cfg.NodeIDFile)
	if err != nil {
		log.Fatalf("node-id: %v", err)
	}
	log.Printf("[node] starting  mode=%s  nodeId=%s  port=%d  mgmt=%d",
		cfg.Mode, nodeId, cfg.Port, cfg.MgmtPort)

	// Resolve license, authenticates with Zashiron API or verifies local .zlic file.
	lic, err := resolveLicense(cfg, nodeId)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[node] license error:", err)
		os.Exit(1)
	}
	log.Printf("[license] org=%q  plan=%s  mode=%s", lic.OrgName, lic.Plan, lic.Mode)

	// Build the relay implementation based on mode.
	var relay Relay
	switch strings.ToLower(cfg.Mode) {
	case "primary":
		h := newHub(nodeId, lic, cfg)
		go h.run()
		relay = h
		log.Printf("[node] primary hub ready")
	case "branch":
		if cfg.PrimaryURL == "" {
			log.Fatal("[node] --primary-url is required in branch mode")
		}
		relay = newBranchProxy(nodeId, lic, cfg)
		log.Printf("[node] branch proxy → %s", cfg.PrimaryURL)
	default:
		log.Fatalf("[node] unknown mode %q, must be primary or branch", cfg.Mode)
	}

	// HTTP mux: WebSocket endpoint + admin kick.
	wsMux := http.NewServeMux()
	wsMux.HandleFunc("/ws", relay.ServeWS)
	wsMux.Handle("/admin/kick/", makeKickHandler(relay, cfg.AdminKey))
	wsServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Port),
		Handler: wsMux,
	}

	// Management server (separate port, not internet-facing).
	mgmtMux := http.NewServeMux()
	setupManagement(mgmtMux, relay, nodeId, cfg)
	mgmtServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.MgmtPort),
		Handler: mgmtMux,
	}

	// Heartbeat and telemetry goroutines.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	startTime := time.Now()

	// Relay traffic analytics: transfers, bytes, message counts, and per device
	// totals. Created before the servers accept connections so no traffic is
	// missed. The hub records into the process wide analyticsStore.
	analyticsStore = newAnalytics()

	// Live metrics sampler (CPU / memory / device count) for the web UI charts.
	metrics := newMetricsCollector(relay, 180)
	go metrics.run(ctx, 2*time.Second)

	// Workflow orchestration engine: persisted services + workflows, executed on
	// manual / event / schedule / webhook triggers. Data lives beside the binary.
	dataDir := filepath.Join(filepath.Dir(cfg.ConfigFile), "enclave-data")
	store := newWorkflowStore(dataDir)
	engine := newWorkflowEngine(store)
	engine.Start(ctx, nodeEvents)

	// Mount the rich Enclave Node Space API on the management server.
	registerAPI(mgmtMux, &apiDeps{
		cfg:       cfg,
		nodeId:    nodeId,
		lic:       lic,
		relay:     relay,
		startTime: startTime,
		logs:      logBuffer,
		metrics:   metrics,
		analytics: analyticsStore,
		store:     store,
		engine:    engine,
		restart: func() {
			exe, err := os.Executable()
			if err != nil {
				log.Printf("[control] restart failed, cannot resolve executable: %v", err)
				return
			}
			log.Printf("[control] restart requested via Enclave Node Space, re-executing")
			doRestart(exe)
		},
	})
	go runHeartbeat(ctx, cfg, nodeId, startTime, func() {
		log.Printf("[node] heartbeat triggered shutdown")
		cancel()
	})
	go runTelemetry(ctx, cfg, nodeId, relay, startTime)

	// Start both servers.
	go func() {
		log.Printf("[node] WebSocket server listening on :%d", cfg.Port)
		if err := wsServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[node] WS server error: %v", err)
		}
	}()
	go func() {
		log.Printf("[node] Management server listening on :%d", cfg.MgmtPort)
		if err := mgmtServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[node] Mgmt server error: %v", err)
		}
	}()

	// Block until OS signal or subscription revocation.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	select {
	case sig := <-sigCh:
		log.Printf("[node] received %v, shutting down", sig)
	case <-ctx.Done():
		log.Printf("[node] context cancelled, shutting down")
	}

	// Graceful drain: give in-flight transfers up to 30 s to complete.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	cancel() // stop heartbeat / telemetry goroutines
	_ = wsServer.Shutdown(shutdownCtx)
	_ = mgmtServer.Shutdown(shutdownCtx)

	// Deregister from Zashiron (best-effort; skipped in air-gapped mode).
	if cfg.LicenseFile == "" {
		deregisterNode(cfg, nodeId)
	}

	log.Printf("[node] shutdown complete")
}
