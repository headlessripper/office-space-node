# EnclaveGuard Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add EnclaveGuard, a Windows tray-app GUI variant of the office-space-node relay, running the relay in-process behind a NetBird-style popup UI anchored above the tray icon, branded with the Enclave identity, with full config control and a solid set of utility features (autostart, single-instance, crash-restart, self-update, notifications, debug bundle, log viewer).

**Architecture:** Move all relay/license/update logic out of `package main` into an importable `internal/node` package shared by two binaries: the unchanged headless `office-space-node` (thin CLI wrapper) and the new `EnclaveGuard` (Wails v2 + React/Tailwind frontend, `energye/systray` for the tray icon, native Win32 syscalls for the borderless tray-anchored popup). A new `node.Manager` type gives both binaries a `Start`/`Stop`/`Restart`/`Status` lifecycle API so the GUI can bring the relay up and down repeatedly in one process.

**Tech Stack:** Go 1.22+ (repo currently on 1.26.3), Wails v2.13, React + TypeScript + Tailwind CSS (Vite), `energye/systray`, `golang.org/x/sys/windows`, `github.com/Microsoft/go-winio`, `github.com/go-toast/toast`.

## Global Constraints

- Windows only for v1 (spec §Non-goals). Every new native package uses a `//go:build windows` tag; nothing in this plan targets macOS/Linux.
- The headless `office-space-node` binary's runtime behavior must not change — this plan moves its code, it does not rewrite it (spec §Architecture).
- Config changes apply on an explicit Restart action, never automatically (spec §Config & settings storage).
- `config.json` is stored in plaintext under the per-user `%APPDATA%\EnclaveGuard\` directory — same posture as today's `.env` (spec §Non-goals, §Config & settings storage).
- Crash-restart caps at 5 restarts / 5-minute rolling window, then stops and surfaces a persistent error (spec §Process lifecycle).
- EnclaveGuard's self-update uses platform key `enclaveguard-windows-amd64`, distinct from the headless binary's `windows-amd64` (spec §Utility features → implementation mapping).
- Module path is `github.com/zashiron/office-space-node` (from `go.mod`) — do not change it.
- New Go dependencies confirmed to resolve and build in this environment: `github.com/energye/systray`, `github.com/go-toast/toast`, `github.com/Microsoft/go-winio`, `golang.org/x/sys/windows/registry`. Wails CLI v2.13.0 is installed at `%GOPATH%\bin\wails.exe`; `wails doctor` reports this machine ready (WebView2, Node v24, npm v11 all present).

---

## Phase 1 — Refactor into `internal/node` (mechanical) + `Manager`

Tasks 1–5 are **pure package moves**: file content is unchanged except the `package` line (and the two small fixes called out in the spec). There is no new behavior to drive with a red/green test cycle, so each of these tasks substitutes "move, fix package line, `go build ./...` succeeds" for the TDD steps — this is intentional, not a shortcut around the rule (TDD applies to new/changed behavior; a package-line rename has none). Tasks 6 onward introduce genuinely new logic (`Manager`) and follow full TDD.

### Task 1: Move `config.go` into `internal/node`, add `PlatformKeyOverride`

**Files:**
- Create: `internal/node/config.go` (moved from `config.go`)
- Delete (at end of Phase 1, Task 10): root `config.go`

**Interfaces:**
- Produces: `node.Config` (exported struct, all fields exported as today), `node.Version` (package var), `node.ParseConfigFlags() *Config` (renamed from `parseConfig`), `node.Config.PlatformKeyOverride string` (new field)

- [ ] **Step 1:** Create the directory and move the file with git so history follows it:

```bash
mkdir -p internal/node
git mv config.go internal/node/config.go
```

- [ ] **Step 2:** Edit `internal/node/config.go` — change the package line, rename `parseConfig` to `ParseConfigFlags`, add the new field:

```go
package node

import (
	"flag"
	"fmt"
	"os"
	"strconv"
)

var Version = "dev"

type Config struct {
	OrgKey      string
	AdminKey    string
	Mode        string
	PrimaryURL  string
	Host        string
	Port        int
	MgmtPort    int
	APIURL      string
	LicenseFile string
	NodeIDFile  string
	Version     string
	// PlatformKeyOverride, when set, is used instead of the runtime
	// GOOS-GOARCH pair to pick a release asset during self-update — lets a
	// second binary built from this same package (EnclaveGuard) receive its
	// own artifact instead of the headless binary's.
	PlatformKeyOverride string
}

func ParseConfigFlags() *Config {
	cfg := &Config{}

	flag.StringVar(&cfg.OrgKey, "org-key", envStr("OFFICE_SPACE_ORG_KEY", ""), "Organisation API key")
	flag.StringVar(&cfg.AdminKey, "admin-key", envStr("OFFICE_SPACE_ADMIN_KEY", ""), "Admin key for /admin/* endpoints")
	flag.StringVar(&cfg.Mode, "mode", envStr("OFFICE_SPACE_MODE", "primary"), "Node mode: primary | branch")
	flag.StringVar(&cfg.PrimaryURL, "primary-url", envStr("OFFICE_SPACE_PRIMARY_URL", ""), "Primary WebSocket URL (branch mode only)")
	flag.StringVar(&cfg.Host, "host", envStr("OFFICE_SPACE_HOST", ""), "Advertised hostname/IP for this node")
	flag.IntVar(&cfg.Port, "port", envInt("OFFICE_SPACE_PORT", 47825), "WebSocket server port")
	flag.IntVar(&cfg.MgmtPort, "mgmt-port", envInt("OFFICE_SPACE_MGMT_PORT", 47826), "Management HTTP port")
	flag.StringVar(&cfg.APIURL, "api-url", envStr("OFFICE_SPACE_API_URL", "https://zashiron.org"), "Zashiron API base URL")
	flag.StringVar(&cfg.LicenseFile, "license-file", envStr("OFFICE_SPACE_LICENSE_FILE", ""), "Path to .zlic file (air-gapped mode)")
	flag.StringVar(&cfg.NodeIDFile, "node-id-file", envStr("OFFICE_SPACE_NODE_ID_FILE", "node-id"), "Path to persist node UUID")
	flag.StringVar(&cfg.Version, "version-string", Version, "Version string reported to the API")

	showVersion := flag.Bool("version", false, "Print version and exit")

	flag.Parse()

	if *showVersion {
		fmt.Println("office-space-node", Version)
		os.Exit(0)
	}
	return cfg
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
```

- [ ] **Step 3:** Verify the package at least parses (it won't build standalone yet — other files it depends on haven't moved). Run:

```bash
gofmt -l internal/node/config.go
```

Expected: no output (means it's valid, gofmt-clean Go).

- [ ] **Step 4:** Commit:

```bash
git add internal/node/config.go
git commit -m "refactor: move config.go into internal/node, add PlatformKeyOverride"
```

### Task 2: Move `license.go`, `heartbeat.go`, `telemetry.go`, `sysmetrics.go` into `internal/node`

**Files:**
- Create: `internal/node/license.go`, `internal/node/heartbeat.go`, `internal/node/telemetry.go`, `internal/node/sysmetrics.go`
- Delete (Task 10): root equivalents

**Interfaces:**
- Produces: `node.LicenseInfo`, `node.LicenseMode`/`LicenseModeOnline`/`LicenseModeAirgapped`, `node.resolveLicenseFunc` (new package var, unexported — see Step 2), `node.loadOrCreateNodeID`, `node.runHeartbeat`, `node.runTelemetry`, `node.deregisterNode`, `node.getCPUPercent`, `node.getMemMB` (all unexported, used only within `internal/node`)

- [ ] **Step 1:** Move the files:

```bash
git mv license.go internal/node/license.go
git mv heartbeat.go internal/node/heartbeat.go
git mv telemetry.go internal/node/telemetry.go
git mv sysmetrics.go internal/node/sysmetrics.go
```

- [ ] **Step 2:** In `internal/node/license.go`, change `package main` to `package node`, and add one line right after the `resolveLicense` function so `Manager` (Task 6) can swap it out in tests without touching real crypto or the network:

```go
// resolveLicenseFunc is resolveLicense by default; tests override it to
// avoid making real network calls or requiring a signed license file.
var resolveLicenseFunc = resolveLicense
```

Add this immediately below the existing `resolveLicense` function definition (do not change `resolveLicense` itself).

- [ ] **Step 3:** In `internal/node/heartbeat.go`, `internal/node/telemetry.go`, `internal/node/sysmetrics.go`, change only the package line: `package main` → `package node`. No other edits.

- [ ] **Step 4:** Verify:

```bash
gofmt -l internal/node/license.go internal/node/heartbeat.go internal/node/telemetry.go internal/node/sysmetrics.go
```

Expected: no output.

- [ ] **Step 5:** Commit:

```bash
git add internal/node/license.go internal/node/heartbeat.go internal/node/telemetry.go internal/node/sysmetrics.go
git commit -m "refactor: move license/heartbeat/telemetry/sysmetrics into internal/node"
```

### Task 3: Move `hub.go`, `branch.go`, `management.go` into `internal/node`

**Files:**
- Create: `internal/node/hub.go`, `internal/node/branch.go`, `internal/node/management.go`
- Delete (Task 10): root equivalents

**Interfaces:**
- Produces: `node.Hub`, `node.BranchProxy`, `node.Relay` (interface), `node.ConnectionInfo`, `node.newHub`, `node.newBranchProxy`, `node.makeKickHandler`, `node.setupManagement` (all as today, package changed to `node`)

- [ ] **Step 1:** Move the files:

```bash
git mv hub.go internal/node/hub.go
git mv branch.go internal/node/branch.go
git mv management.go internal/node/management.go
```

- [ ] **Step 2:** In all three files, change only the package line: `package main` → `package node`. No other edits — `hub.go` and `branch.go` reference each other's unexported symbols (`hubSnapshot`, `writeWait`, `maxMessageSize`, `upgrader`), which stay valid since they're now in the same package together.

- [ ] **Step 3:** Verify:

```bash
gofmt -l internal/node/hub.go internal/node/branch.go internal/node/management.go
```

Expected: no output.

- [ ] **Step 4:** Commit:

```bash
git add internal/node/hub.go internal/node/branch.go internal/node/management.go
git commit -m "refactor: move hub/branch/management into internal/node"
```

### Task 4: Move `update.go` into `internal/node`, fix `extractBinary` and add `platformKey`

This is the one "mechanical move" task with real behavior changes — both are called out explicitly in the spec.

**Files:**
- Create: `internal/node/update.go` (moved from `update.go`)
- Delete (Task 10): root `update.go`

**Interfaces:**
- Consumes: `node.Config.PlatformKeyOverride` (Task 1)
- Produces: `node.checkAndUpdate`, `node.platformKey` (renamed from `currentPlatformKey`, now takes an override param), `node.extractBinary` (binary-name-agnostic)

- [ ] **Step 1:** Move the file:

```bash
git mv update.go internal/node/update.go
```

- [ ] **Step 2:** Edit `internal/node/update.go`: change the package line to `package node`, then replace `currentPlatformKey` with `platformKey`:

Replace:
```go
// currentPlatformKey returns the canonical platform key matching the running binary
// (e.g. "linux-amd64", "darwin-arm64", "windows-amd64").
func currentPlatformKey() string {
	os   := runtime.GOOS
	arch := runtime.GOARCH
	// Normalise arm variant names to match release asset names.
	if arch == "x86_64" {
		arch = "amd64"
	}
	return os + "-" + arch
}
```

With:
```go
// platformKey returns the release platform key for this build. If override
// is non-empty (set via Config.PlatformKeyOverride — used by EnclaveGuard so
// it receives its own release artifact instead of the headless binary's) it
// wins; otherwise it's derived from the runtime GOOS-GOARCH pair (e.g.
// "linux-amd64", "darwin-arm64", "windows-amd64").
func platformKey(override string) string {
	if override != "" {
		return override
	}
	osName := runtime.GOOS
	arch := runtime.GOARCH
	if arch == "x86_64" {
		arch = "amd64"
	}
	return osName + "-" + arch
}
```

- [ ] **Step 3:** In `checkAndUpdate`, change the call site from `currentPlatformKey()` to `platformKey(cfg.PlatformKeyOverride)`:

```go
	platformKeyStr := platformKey(cfg.PlatformKeyOverride)
	plat, ok := rel.Platforms[platformKeyStr]
	if !ok {
		log.Printf("[update] no release asset found for platform %q — skipping update", platformKeyStr)
		return
	}
```

(This replaces the existing `platformKey := currentPlatformKey()` / `plat, ok := rel.Platforms[platformKey]` lines — same logic, new source of the key.)

- [ ] **Step 4:** Replace `extractBinary` so it derives the expected binary name from the running executable's own filename instead of hardcoding `"office-space-node"`:

Replace:
```go
func extractBinary(archivePath, exe string) (string, error) {
	data, err := os.ReadFile(archivePath)
	if err != nil {
		return "", err
	}

	binName := "office-space-node"
	if runtime.GOOS == "windows" {
		binName = "office-space-node.exe"
	}
	outPath := exe + ".new"
```

With:
```go
func extractBinary(archivePath, exe string) (string, error) {
	data, err := os.ReadFile(archivePath)
	if err != nil {
		return "", err
	}

	// exe is the path of the currently-running executable (e.g.
	// "...\office-space-node.exe" or "...\EnclaveGuard.exe") — the archive
	// is expected to bundle a binary with that same base name, so this
	// works unmodified for any binary built from this package.
	binName := filepath.Base(exe)
	outPath := exe + ".new"
```

(The rest of the function is unchanged.)

- [ ] **Step 5:** Build to confirm no leftover references to the removed function name:

```bash
grep -rn "currentPlatformKey" internal/node/
```

Expected: no output (all call sites updated).

- [ ] **Step 6:** Commit:

```bash
git add internal/node/update.go
git commit -m "fix: make self-update binary-name-agnostic and platform-key overridable"
```

### Task 5: Move `restart_windows.go`, `restart_unix.go` into `internal/node`

**Files:**
- Create: `internal/node/restart_windows.go`, `internal/node/restart_unix.go`
- Delete (Task 10): root equivalents

- [ ] **Step 1:** Move the files:

```bash
git mv restart_windows.go internal/node/restart_windows.go
git mv restart_unix.go internal/node/restart_unix.go
```

- [ ] **Step 2:** Change only the package line in both (keep the existing `//go:build windows` / `//go:build !windows` tags): `package main` → `package node`.

- [ ] **Step 3:** Verify:

```bash
gofmt -l internal/node/restart_windows.go internal/node/restart_unix.go
```

Expected: no output.

- [ ] **Step 4:** Commit:

```bash
git add internal/node/restart_windows.go internal/node/restart_unix.go
git commit -m "refactor: move restart_windows/restart_unix into internal/node"
```

### Task 6: `node.Manager` — core Start/Stop/Restart/Status lifecycle

This is the first genuinely new code in the plan — full TDD.

**Files:**
- Create: `internal/node/manager.go`
- Test: `internal/node/manager_test.go`

**Interfaces:**
- Consumes: `Config`, `Relay`, `ConnectionInfo`, `LicenseInfo`, `loadOrCreateNodeID`, `resolveLicenseFunc`, `newHub`, `newBranchProxy`, `makeKickHandler`, `setupManagement`, `runHeartbeat`, `runTelemetry` (all from Tasks 1–3, same package)
- Produces: `NewManager() *Manager`, `(*Manager).Start(cfg Config) error`, `(*Manager).Stop() error`, `(*Manager).Restart(cfg Config) error`, `(*Manager).Status() StatusSnapshot`, `(*Manager).Connections() []ConnectionInfo`, `(*Manager).Kick(deviceId string) bool`, `type StatusSnapshot struct{...}`

- [ ] **Step 1: Write the failing test** — `internal/node/manager_test.go`:

```go
package node

import (
	"path/filepath"
	"testing"
)

func TestManagerStartStopRestartLifecycle(t *testing.T) {
	origResolve := resolveLicenseFunc
	resolveLicenseFunc = func(cfg *Config, nodeId string) (*LicenseInfo, error) {
		return &LicenseInfo{Plan: "business", OrgName: "Test Org", Relay: true, Mode: LicenseModeOnline}, nil
	}
	t.Cleanup(func() { resolveLicenseFunc = origResolve })

	dir := t.TempDir()
	cfg := Config{
		Mode:       "primary",
		Port:       0, // OS-assigned — avoids port collisions between test runs
		MgmtPort:   0,
		NodeIDFile: filepath.Join(dir, "node-id"),
		APIURL:     "https://example.invalid", // heartbeat/telemetry are best-effort and fail silently
	}

	mgr := NewManager()
	if err := mgr.Start(cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !mgr.Status().Running {
		t.Fatal("expected Running=true after Start")
	}
	if err := mgr.Start(cfg); err == nil {
		t.Fatal("expected an error starting an already-running manager")
	}

	if err := mgr.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if mgr.Status().Running {
		t.Fatal("expected Running=false after Stop")
	}

	if err := mgr.Restart(cfg); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if !mgr.Status().Running {
		t.Fatal("expected Running=true after Restart")
	}
	_ = mgr.Stop()
}

var errLicenseDeniedForTest = errors.New("license denied")

func TestManagerStartFailsOnLicenseError(t *testing.T) {
	origResolve := resolveLicenseFunc
	resolveLicenseFunc = func(cfg *Config, nodeId string) (*LicenseInfo, error) {
		return nil, errLicenseDeniedForTest
	}
	t.Cleanup(func() { resolveLicenseFunc = origResolve })

	dir := t.TempDir()
	cfg := Config{Mode: "primary", NodeIDFile: filepath.Join(dir, "node-id")}

	mgr := NewManager()
	if err := mgr.Start(cfg); err == nil {
		t.Fatal("expected Start to fail when the license can't be resolved")
	}
	if mgr.Status().Running {
		t.Fatal("Running should stay false after a failed Start")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/node/... -run TestManager -v`
Expected: FAIL — `Manager`, `NewManager`, `errLicenseDenied` undefined (they don't exist yet).

- [ ] **Step 3: Write minimal implementation** — `internal/node/manager.go`:

```go
package node

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

var errLicenseDenied = errors.New("license denied")

// StatusSnapshot is a point-in-time read of the manager's state, safe to
// serialize directly to a UI.
type StatusSnapshot struct {
	Running          bool   `json:"running"`
	NodeId           string `json:"nodeId"`
	Mode             string `json:"mode"`
	Version          string `json:"version"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	MgmtPort         int    `json:"mgmtPort"`
	UptimeSeconds    int64  `json:"uptimeSeconds"`
	ConnectedDevices int    `json:"connectedDevices"`
	LicensePlan      string `json:"licensePlan"`
	LicenseOrgName   string `json:"licenseOrgName"`
	LastError        string `json:"lastError,omitempty"`
}

// Manager owns the full lifecycle of one relay instance (WS server, mgmt
// server, heartbeat/telemetry loops) so a long-lived host process — the
// EnclaveGuard GUI, or the headless binary's main() — can Start/Stop/Restart
// it without re-executing. Start/Stop/Restart are not designed to be called
// concurrently from more than one goroutine; callers (the GUI's single
// "apply" button, or main()'s single signal-handling goroutine) already
// serialize them.
type Manager struct {
	mu         sync.Mutex
	cfg        Config
	nodeId     string
	lic        *LicenseInfo
	relay      Relay
	wsServer   *http.Server
	mgmtServer *http.Server
	cancel     context.CancelFunc
	startTime  time.Time
	running    bool
	lastErr    string

	restartTimes []time.Time // crash-restart cap bookkeeping — see Task 7

	// OnEvent, if set, is called for lifecycle/notification-worthy events
	// (device connect/disconnect, crash/restart, update state, license
	// expiry). nil is safe — it's a no-op. Set by EnclaveGuard; left nil by
	// the headless binary, which already logs everything via log.Printf.
	OnEvent func(kind, message string)
}

func NewManager() *Manager {
	return &Manager{}
}

// Start resolves the license, brings up the WS + mgmt servers, and starts
// the heartbeat/telemetry loops. Returns an error without partially
// starting if the license can't be resolved or a port is already in use.
func (m *Manager) Start(cfg Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return fmt.Errorf("already running")
	}

	nodeId, err := loadOrCreateNodeID(cfg.NodeIDFile)
	if err != nil {
		return fmt.Errorf("node-id: %w", err)
	}
	lic, err := resolveLicenseFunc(&cfg, nodeId)
	if err != nil {
		return fmt.Errorf("license: %w", err)
	}

	var relay Relay
	switch strings.ToLower(cfg.Mode) {
	case "primary", "":
		relay = newHub(nodeId, lic, &cfg)
	case "branch":
		if cfg.PrimaryURL == "" {
			return fmt.Errorf("primary-url is required in branch mode")
		}
		relay = newBranchProxy(nodeId, lic, &cfg)
	default:
		return fmt.Errorf("unknown mode %q — must be primary or branch", cfg.Mode)
	}

	wsMux := http.NewServeMux()
	wsMux.HandleFunc("/ws", relay.ServeWS)
	wsMux.Handle("/admin/kick/", makeKickHandler(relay, cfg.AdminKey))
	wsServer := &http.Server{Addr: fmt.Sprintf(":%d", cfg.Port), Handler: wsMux}

	mgmtMux := http.NewServeMux()
	setupManagement(mgmtMux, relay, nodeId, &cfg)
	mgmtServer := &http.Server{Addr: fmt.Sprintf(":%d", cfg.MgmtPort), Handler: mgmtMux}

	ln, err := net.Listen("tcp", wsServer.Addr)
	if err != nil {
		return fmt.Errorf("relay port %d: %w", cfg.Port, err)
	}
	mgmtLn, err := net.Listen("tcp", mgmtServer.Addr)
	if err != nil {
		ln.Close()
		return fmt.Errorf("mgmt port %d: %w", cfg.MgmtPort, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	startTime := time.Now()

	go wsServer.Serve(ln)
	go mgmtServer.Serve(mgmtLn)
	go runHeartbeat(ctx, &cfg, nodeId, startTime, func() { _ = m.Stop() })
	go runTelemetry(ctx, &cfg, nodeId, relay, startTime)

	if h, ok := relay.(*Hub); ok {
		go m.runSupervised(func() { h.run() }, func(reason string) {
			m.fireEvent("relay_crash_loop_stopped", reason)
		})
	}
	go m.watchConnections(ctx)
	go m.watchLicenseExpiry(ctx, lic)

	m.cfg = cfg
	m.nodeId = nodeId
	m.lic = lic
	m.relay = relay
	m.wsServer = wsServer
	m.mgmtServer = mgmtServer
	m.cancel = cancel
	m.startTime = startTime
	m.running = true
	m.lastErr = ""
	return nil
}

// Stop shuts down the WS + mgmt servers and cancels the background loops.
func (m *Manager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running {
		return fmt.Errorf("not running")
	}
	m.cancel()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = m.wsServer.Shutdown(shutdownCtx)
	_ = m.mgmtServer.Shutdown(shutdownCtx)
	m.running = false
	return nil
}

// Restart stops (ignoring a "not running" error) and starts again with cfg.
func (m *Manager) Restart(cfg Config) error {
	_ = m.Stop()
	return m.Start(cfg)
}

// Status returns a live snapshot for a UI.
func (m *Manager) Status() StatusSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := StatusSnapshot{
		Running:   m.running,
		NodeId:    m.nodeId,
		Mode:      m.cfg.Mode,
		Version:   m.cfg.Version,
		Host:      m.cfg.Host,
		Port:      m.cfg.Port,
		MgmtPort:  m.cfg.MgmtPort,
		LastError: m.lastErr,
	}
	if m.running {
		s.UptimeSeconds = int64(time.Since(m.startTime).Seconds())
	}
	if m.relay != nil {
		s.ConnectedDevices = m.relay.ConnectedCount()
	}
	if m.lic != nil {
		s.LicensePlan = m.lic.Plan
		s.LicenseOrgName = m.lic.OrgName
	}
	return s
}

// Connections returns the live connected-device list, or nil if not running.
func (m *Manager) Connections() []ConnectionInfo {
	m.mu.Lock()
	relay := m.relay
	m.mu.Unlock()
	if relay == nil {
		return nil
	}
	return relay.Connections()
}

// Kick force-disconnects a device. False if not running or not found.
func (m *Manager) Kick(deviceId string) bool {
	m.mu.Lock()
	relay := m.relay
	m.mu.Unlock()
	if relay == nil {
		return false
	}
	return relay.Kick(deviceId)
}

func (m *Manager) fireEvent(kind, message string) {
	if m.OnEvent != nil {
		m.OnEvent(kind, message)
	}
}
```

`runSupervised`, `watchConnections`, and `watchLicenseExpiry` are referenced above but implemented in Task 7 and Task 8 — add temporary stubs now so this compiles, then replace them there:

```go
// --- temporary stubs, replaced in Task 7 (runSupervised) and Task 8 (watchConnections, watchLicenseExpiry) ---
func (m *Manager) runSupervised(fn func(), onGiveUp func(reason string)) { fn() }
func (m *Manager) watchConnections(ctx context.Context)                 {}
func (m *Manager) watchLicenseExpiry(ctx context.Context, lic *LicenseInfo) {}
```

Add the stub block at the bottom of `manager.go` for now.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/node/... -run TestManager -v`
Expected: PASS (both `TestManagerStartStopRestartLifecycle` and `TestManagerStartFailsOnLicenseError`).

- [ ] **Step 5: Commit**

```bash
git add internal/node/manager.go internal/node/manager_test.go
git commit -m "feat: add node.Manager with Start/Stop/Restart/Status lifecycle"
```

### Task 7: Crash-restart cap — `recordRestart` + `runSupervised`

Replaces the Task 6 stub for `runSupervised` with the real recover()-wrapped, capped-restart supervisor. The cap bookkeeping is extracted into a pure function so it's fully unit-testable independent of goroutines/timing.

**Files:**
- Modify: `internal/node/manager.go` (replace the `runSupervised` stub; add `recordRestart`, constants)
- Test: `internal/node/manager_test.go` (append)

**Interfaces:**
- Consumes: `Manager.restartTimes`, `Manager.fireEvent` (Task 6)
- Produces: `recordRestart(times []time.Time, now time.Time) (kept []time.Time, tooMany bool)`, real `(*Manager).runSupervised(fn func(), onGiveUp func(string))`, constants `crashRestartLimit`, `crashRestartWindow`

- [ ] **Step 1: Write the failing test** — append to `internal/node/manager_test.go`:

```go
func TestRecordRestart_DropsOldEntriesOutsideWindow(t *testing.T) {
	now := time.Now()
	old := now.Add(-10 * time.Minute)
	kept, tooMany := recordRestart([]time.Time{old}, now)
	if len(kept) != 1 {
		t.Fatalf("expected the stale entry to be dropped, kept=%v", kept)
	}
	if tooMany {
		t.Fatal("one recent restart should not trip the cap")
	}
}

func TestRecordRestart_TripsAtLimit(t *testing.T) {
	now := time.Now()
	var times []time.Time
	for i := 0; i < crashRestartLimit; i++ {
		times = append(times, now.Add(-time.Duration(i)*time.Second))
	}
	_, tooMany := recordRestart(times, now)
	if !tooMany {
		t.Fatal("the (crashRestartLimit+1)th restart should trip the cap")
	}
}

func TestRunSupervised_RestartsAfterPanicUpToLimit(t *testing.T) {
	m := NewManager()
	m.running = true
	calls := 0
	gaveUp := false

	m.runSupervised(func() {
		calls++
		if calls <= crashRestartLimit {
			panic("boom")
		}
		m.running = false // simulate a clean stop on the final call
	}, func(reason string) { gaveUp = true })

	if gaveUp {
		t.Fatal("should not have given up — panics stayed within the limit")
	}
	if calls != crashRestartLimit+1 {
		t.Fatalf("expected %d calls, got %d", crashRestartLimit+1, calls)
	}
}

func TestRunSupervised_GivesUpAfterExceedingLimit(t *testing.T) {
	m := NewManager()
	m.running = true
	calls := 0
	var giveUpReason string

	m.runSupervised(func() {
		calls++
		panic("boom")
	}, func(reason string) { giveUpReason = reason })

	if giveUpReason == "" {
		t.Fatal("expected onGiveUp to be called")
	}
	if calls != crashRestartLimit+1 {
		t.Fatalf("expected exactly %d calls before giving up, got %d", crashRestartLimit+1, calls)
	}
	if m.running {
		t.Fatal("running should be false after giving up")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/node/... -run "TestRecordRestart|TestRunSupervised" -v`
Expected: FAIL — `recordRestart` undefined, and the stub `runSupervised` (which just calls `fn()` once) makes the restart-count assertions fail.

- [ ] **Step 3: Write minimal implementation** — in `internal/node/manager.go`, delete the temporary `runSupervised` stub from Task 6 and replace it with:

```go
const (
	crashRestartLimit  = 5
	crashRestartWindow = 5 * time.Minute
)

// recordRestart appends now to times, drops entries older than
// crashRestartWindow, and reports whether the crash-restart cap has been
// exceeded. Pure function so the cap logic is unit-testable without
// spinning up real goroutines or waiting on real time.
func recordRestart(times []time.Time, now time.Time) (kept []time.Time, tooMany bool) {
	cutoff := now.Add(-crashRestartWindow)
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	return kept, len(kept) > crashRestartLimit
}

// runSupervised runs fn with panic recovery, restarting it up to
// crashRestartLimit times within crashRestartWindow. If fn returns normally
// (not via panic) and m.running has been set to false in the meantime (by
// Stop()), it exits without treating that as a crash. onGiveUp is called
// once if the cap is exceeded.
func (m *Manager) runSupervised(fn func(), onGiveUp func(reason string)) {
	for {
		func() {
			defer func() {
				if r := recover(); r != nil {
					m.fireEvent("relay_crash", fmt.Sprintf("%v", r))
				}
			}()
			fn()
		}()

		m.mu.Lock()
		if !m.running {
			m.mu.Unlock()
			return
		}
		var tooMany bool
		m.restartTimes, tooMany = recordRestart(m.restartTimes, time.Now())
		if tooMany {
			m.lastErr = "relay crashed repeatedly — auto-restart stopped"
			m.running = false
		}
		m.mu.Unlock()

		if tooMany {
			onGiveUp(m.lastErr)
			return
		}
		m.fireEvent("relay_restarted", "relay restarted after a crash")
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/node/... -run "TestRecordRestart|TestRunSupervised" -v`
Expected: PASS (all four tests).

- [ ] **Step 5: Commit**

```bash
git add internal/node/manager.go internal/node/manager_test.go
git commit -m "feat: cap crash-restart at 5/5min with a unit-tested supervisor"
```

### Task 8: Connection-change and license-expiry notifications

Replaces the Task 6 stubs for `watchConnections` and `watchLicenseExpiry`.

**Files:**
- Modify: `internal/node/manager.go`
- Test: `internal/node/manager_test.go` (append)

**Interfaces:**
- Consumes: `Manager.Connections()`, `Manager.fireEvent` (Task 6), `LicenseInfo.ExpiresAt`/`Mode` (Task 2)
- Produces: real `(*Manager).watchConnections(ctx)`, real `(*Manager).watchLicenseExpiry(ctx, lic)`, `diffConnections(prev, cur map[string]bool) (joined, left []string)` (pure helper, tested)

- [ ] **Step 1: Write the failing test** — append to `internal/node/manager_test.go`:

```go
func TestDiffConnections(t *testing.T) {
	prev := map[string]bool{"a": true, "b": true}
	cur := map[string]bool{"b": true, "c": true}

	joined, left := diffConnections(prev, cur)

	if len(joined) != 1 || joined[0] != "c" {
		t.Fatalf("joined = %v, want [c]", joined)
	}
	if len(left) != 1 || left[0] != "a" {
		t.Fatalf("left = %v, want [a]", left)
	}
}

func TestDiffConnections_NilPrevReportsNothing(t *testing.T) {
	cur := map[string]bool{"a": true}
	joined, left := diffConnections(nil, cur)
	if len(joined) != 0 || len(left) != 0 {
		t.Fatalf("first observation should report no changes, got joined=%v left=%v", joined, left)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/node/... -run TestDiffConnections -v`
Expected: FAIL — `diffConnections` undefined.

- [ ] **Step 3: Write minimal implementation** — in `internal/node/manager.go`, delete the two Task 6 stubs and replace with:

```go
// diffConnections reports which device IDs are newly present in cur but
// absent from prev (joined) and vice versa (left). A nil prev (first
// observation) reports no changes — there's nothing to compare against yet.
func diffConnections(prev, cur map[string]bool) (joined, left []string) {
	if prev == nil {
		return nil, nil
	}
	for id := range cur {
		if !prev[id] {
			joined = append(joined, id)
		}
	}
	for id := range prev {
		if !cur[id] {
			left = append(left, id)
		}
	}
	return joined, left
}

// watchConnections polls Connections() every 2s and fires device_connected /
// device_disconnected events on change. Polling (rather than hooking into
// Hub directly) keeps hub.go untouched — it's a pure move per Task 3.
func (m *Manager) watchConnections(ctx context.Context) {
	var prev map[string]bool
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			conns := m.Connections()
			cur := make(map[string]bool, len(conns))
			byId := make(map[string]ConnectionInfo, len(conns))
			for _, c := range conns {
				cur[c.DeviceId] = true
				byId[c.DeviceId] = c
			}
			joined, left := diffConnections(prev, cur)
			for _, id := range joined {
				name := id
				if c, ok := byId[id]; ok && c.Name != "" {
					name = c.Name
				}
				m.fireEvent("device_connected", fmt.Sprintf("%s connected", name))
			}
			for _, id := range left {
				m.fireEvent("device_disconnected", fmt.Sprintf("%s disconnected", id))
			}
			prev = cur
		}
	}
}

// watchLicenseExpiry fires a one-time license_expiring_soon event when an
// air-gapped license is within 7 days of expiry, then checks daily. Online
// licenses have no local expiry to watch (validity is enforced server-side
// via heartbeat), so this is a no-op for them.
func (m *Manager) watchLicenseExpiry(ctx context.Context, lic *LicenseInfo) {
	if lic == nil || lic.Mode != LicenseModeAirgapped || lic.ExpiresAt.IsZero() {
		return
	}
	warnAt := lic.ExpiresAt.Add(-7 * 24 * time.Hour)
	warn := func() {
		if now := time.Now(); now.After(warnAt) && now.Before(lic.ExpiresAt) {
			m.fireEvent("license_expiring_soon", fmt.Sprintf("License expires %s", lic.ExpiresAt.Format("Jan 2, 2006")))
		}
	}
	warn()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			warn()
		}
	}
}
```

Also update the two call sites in `Start()` (Task 6) from the stub signatures — they already match (`m.watchConnections(ctx)`, `m.watchLicenseExpiry(ctx, lic)`), so no change needed there.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/node/... -v`
Expected: PASS — every test added in Tasks 6, 7, and 8.

- [ ] **Step 5: Commit**

```bash
git add internal/node/manager.go internal/node/manager_test.go
git commit -m "feat: fire device connect/disconnect and license-expiry events"
```

### Task 9: `CheckForUpdate`

**Files:**
- Modify: `internal/node/manager.go`
- Test: `internal/node/manager_test.go` (append)

**Interfaces:**
- Consumes: `callHeartbeat`, `isCleanSemver`, `isNewerVersion`, `checkAndUpdate` (Task 2/4, same package)
- Produces: `type UpdateCheckResult struct{...}`, `(*Manager).CheckForUpdate() (UpdateCheckResult, error)`

- [ ] **Step 1: Write the failing test** — append to `internal/node/manager_test.go`:

```go
func TestCheckForUpdate_RequiresRelayStartedAtLeastOnce(t *testing.T) {
	mgr := NewManager()
	_, err := mgr.CheckForUpdate()
	if err == nil {
		t.Fatal("expected an error checking for updates before the relay has ever started")
	}
}

func TestCheckForUpdate_RejectsAirgapped(t *testing.T) {
	origResolve := resolveLicenseFunc
	resolveLicenseFunc = func(cfg *Config, nodeId string) (*LicenseInfo, error) {
		return &LicenseInfo{Plan: "enterprise", Mode: LicenseModeAirgapped}, nil
	}
	t.Cleanup(func() { resolveLicenseFunc = origResolve })

	dir := t.TempDir()
	cfg := Config{Mode: "primary", LicenseFile: "dummy.zlic", NodeIDFile: filepath.Join(dir, "node-id")}
	mgr := NewManager()
	if err := mgr.Start(cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer mgr.Stop()

	_, err := mgr.CheckForUpdate()
	if err == nil {
		t.Fatal("expected air-gapped nodes to reject update checks")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/node/... -run TestCheckForUpdate -v`
Expected: FAIL — `CheckForUpdate` undefined.

- [ ] **Step 3: Write minimal implementation** — append to `internal/node/manager.go`:

```go
// UpdateCheckResult is what a UI shows after a manual "Check for updates".
type UpdateCheckResult struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
}

// CheckForUpdate calls the heartbeat endpoint once to learn the latest
// version and, if newer, downloads/verifies/swaps the running binary (see
// update.go). Requires Start to have been called at least once (so a
// nodeId and cfg are available) — the button that calls this is disabled
// in the UI until then.
func (m *Manager) CheckForUpdate() (UpdateCheckResult, error) {
	m.mu.Lock()
	cfg := m.cfg
	nodeId := m.nodeId
	startTime := m.startTime
	m.mu.Unlock()

	if nodeId == "" {
		return UpdateCheckResult{}, fmt.Errorf("start the relay at least once before checking for updates")
	}
	if cfg.LicenseFile != "" {
		return UpdateCheckResult{}, fmt.Errorf("air-gapped nodes do not auto-update")
	}

	resp, err := callHeartbeat(&cfg, nodeId, startTime)
	if err != nil {
		m.fireEvent("update_failed", err.Error())
		return UpdateCheckResult{}, err
	}

	result := UpdateCheckResult{CurrentVersion: cfg.Version, LatestVersion: resp.LatestVersion}
	if resp.LatestVersion != "" && isCleanSemver(resp.LatestVersion) && isNewerVersion(resp.LatestVersion, cfg.Version) {
		result.UpdateAvailable = true
		m.fireEvent("update_available", fmt.Sprintf("EnclaveGuard %s is available", resp.LatestVersion))
		checkAndUpdate(&cfg, resp.LatestVersion, resp.ReleasesAPI)
	}
	return result, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/node/... -v`
Expected: PASS — the full `internal/node` test suite (Tasks 6–9).

- [ ] **Step 5: Commit**

```bash
git add internal/node/manager.go internal/node/manager_test.go
git commit -m "feat: add Manager.CheckForUpdate for manual update checks"
```

### Task 10: Thin `cmd/office-space-node/main.go`; delete old root files

**Files:**
- Create: `cmd/office-space-node/main.go`
- Delete: root `main.go` (the original; everything else was already moved in Tasks 1–5)

**Interfaces:**
- Consumes: `node.ParseConfigFlags`, `node.NewManager`, `node.Manager.Start/Stop/Status`, `node.Version`

- [ ] **Step 1:** Create the directory and the new thin entrypoint:

```bash
mkdir -p cmd/office-space-node
```

`cmd/office-space-node/main.go`:

```go
package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/zashiron/office-space-node/internal/node"
)

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lmsgprefix)
	log.SetPrefix("")

	cfg := node.ParseConfigFlags()

	mgr := node.NewManager()
	if err := mgr.Start(*cfg); err != nil {
		log.Fatalf("[node] %v", err)
	}
	s := mgr.Status()
	log.Printf("[node] starting  mode=%s  nodeId=%s  port=%d  mgmt=%d", s.Mode, s.NodeId, s.Port, s.MgmtPort)
	log.Printf("[license] org=%q  plan=%s", s.LicenseOrgName, s.LicensePlan)
	log.Printf("[node] WebSocket server listening on :%d", s.Port)
	log.Printf("[node] Management server listening on :%d", s.MgmtPort)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	sig := <-sigCh
	log.Printf("[node] received %v — shutting down", sig)

	_ = mgr.Stop()
	log.Printf("[node] shutdown complete")
}
```

Note: the original `main.go` also called `deregisterNode` on shutdown (best-effort, skipped in air-gapped mode) directly. That call is intentionally **not** reproduced here as a top-level call — folding it into `Manager.Stop()` itself is a small, deliberate deviation from "pure move" because deregistration is part of the relay's shutdown, not the CLI's. Do this in this same step: in `internal/node/manager.go`, `Stop()` gains one line before `m.running = false`:

```go
	if m.cfg.LicenseFile == "" {
		deregisterNode(&m.cfg, m.nodeId)
	}
```

Add it right after the two `Shutdown` calls and before `m.running = false`. This preserves the original behavior exactly (best-effort deregister, skipped in air-gapped mode) while keeping it inside `Manager` so EnclaveGuard's Stop button also deregisters correctly — it would otherwise be silently lost.

- [ ] **Step 2:** Delete the old root `main.go` and update `go.mod` module references (none needed — same module, just fewer root files):

```bash
git rm main.go
```

- [ ] **Step 3:** Build both the moved package and the new CLI binary:

```bash
go build ./...
go build -o dist/office-space-node.exe ./cmd/office-space-node
./dist/office-space-node.exe --version
```

Expected: `go build ./...` succeeds with no errors; `--version` prints `office-space-node dev` (or the injected version if built with `-ldflags`).

- [ ] **Step 4:** Run the full test suite to confirm nothing broke:

```bash
go test ./...
```

Expected: PASS (all tests from Tasks 6–9, no other packages have tests yet).

- [ ] **Step 5: Commit**

```bash
git add cmd/office-space-node/main.go internal/node/manager.go
git commit -m "refactor: thin CLI wrapper around node.Manager; fold deregister into Stop"
```

### Task 11: Update `Makefile` and `build.ps1` for the new build paths

**Files:**
- Modify: `Makefile`
- Modify: `build.ps1`

**Interfaces:** none (build tooling only)

- [ ] **Step 1:** In `Makefile`, every `go build ... -o $(BINARY)... .` becomes `... ./cmd/office-space-node`, and the `-X main.Version=` ldflags target becomes the new package path. Edit the `LDFLAGS` line and all five `$(DIST)/$(BINARY)-<platform>` build rules plus the top `build:` rule:

```makefile
LDFLAGS := -ldflags "-X github.com/zashiron/office-space-node/internal/node.Version=$(VERSION) -s -w"
```

```makefile
build:
	go build $(LDFLAGS) -o $(BINARY) ./cmd/office-space-node
```

```makefile
$(DIST)/$(BINARY)-windows-amd64.exe:
	@mkdir -p $(DIST)
	GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o $@ ./cmd/office-space-node
	@echo "  ✓ $@"
```

(Apply the same `./cmd/office-space-node` change to the four other `$(DIST)/$(BINARY)-...` rules — linux-amd64, linux-arm64, darwin-amd64, darwin-arm64 — leaving everything else in each rule unchanged.)

- [ ] **Step 2:** In `build.ps1`, update `$LdFlags` and the `go build` line inside `Build-Dist`:

```powershell
$LdFlags = "-ldflags=-X github.com/zashiron/office-space-node/internal/node.Version=$Version -s -w"
```

```powershell
function Build-Dist {
    Ensure-Dir $Dist
    Write-Host "Building $Binary $Version for all platforms..."
    foreach ($p in $Platforms) {
        $out = "$Dist\$Binary-$($p.OS)-$($p.Arch)$($p.Ext)"
        $env:GOOS = $p.OS; $env:GOARCH = $p.Arch; $env:CGO_ENABLED = "0"
        go build $LdFlags -o $out .\cmd\office-space-node
        Write-Host "  + $out"
    }
    $env:GOOS = $null; $env:GOARCH = $null; $env:CGO_ENABLED = $null
}
```

- [ ] **Step 3:** Verify a full cross-platform dist build still works (Git Bash, since `make` needs it per the Makefile's own header comment):

```bash
make dist
ls dist/
```

Expected: five `office-space-node-<os>-<arch>[.exe]` binaries, no build errors.

- [ ] **Step 4:** Verify the PowerShell path too:

```powershell
.\build.ps1 -Target dist
Get-ChildItem dist
```

Expected: same five binaries produced.

- [ ] **Step 5: Commit**

```bash
git add Makefile build.ps1
git commit -m "build: point office-space-node build scripts at cmd/office-space-node"
```

---

## Phase 2 — Settings store + `.env` import

### Task 12: `internal/settings` — JSON config store

**Files:**
- Create: `internal/settings/store.go`
- Test: `internal/settings/store_test.go`

**Interfaces:**
- Consumes: `node.Config` (Task 1)
- Produces: `settings.Dir() (string, error)`, `settings.Path() (string, error)`, `settings.Load() (node.Config, error)`, `settings.Save(node.Config) error`, `settings.Redacted(node.Config) node.Config`

- [ ] **Step 1: Write the failing test** — `internal/settings/store_test.go`:

```go
package settings

import (
	"path/filepath"
	"testing"

	"github.com/zashiron/office-space-node/internal/node"
)

func TestSaveAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	cfg := node.Config{OrgKey: "org-123", AdminKey: "admin-456", Mode: "primary", Port: 47825}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.OrgKey != cfg.OrgKey || got.Port != cfg.Port {
		t.Fatalf("round-trip mismatch: got %+v, want %+v", got, cfg)
	}

	path, _ := Path()
	if filepath.Dir(path) != filepath.Join(dir, "EnclaveGuard") {
		t.Fatalf("unexpected settings path: %s", path)
	}
}

func TestRedactedMasksSecrets(t *testing.T) {
	cfg := node.Config{OrgKey: "org-123456", AdminKey: "admin-abcdef"}
	r := Redacted(cfg)
	if r.OrgKey == cfg.OrgKey || r.AdminKey == cfg.AdminKey {
		t.Fatal("expected secrets to be masked")
	}
	if r.OrgKey == "" || r.AdminKey == "" {
		t.Fatal("masked value should still be non-empty (shows a value was set)")
	}
}

func TestLoadMissingFileReturnsError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	if _, err := Load(); err == nil {
		t.Fatal("expected an error loading settings that were never saved")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/settings/... -v`
Expected: FAIL — package `internal/settings` doesn't exist yet.

- [ ] **Step 3: Write minimal implementation** — `internal/settings/store.go`:

```go
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/zashiron/office-space-node/internal/node"
)

// Dir returns the per-user directory EnclaveGuard stores its settings in
// (%APPDATA%\EnclaveGuard on Windows).
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "EnclaveGuard"), nil
}

// Path returns the full path to config.json.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load reads config.json. Returns an error (wrapping os.ErrNotExist) if it
// doesn't exist yet — callers use this to detect first run.
func Load() (node.Config, error) {
	var cfg node.Config
	path, err := Path()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Save writes cfg to config.json, creating the directory if needed.
// Permissions are 0600 — same posture as the headless binary's node-id file.
func Save(cfg node.Config) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "config.json")
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// Redacted returns a copy of cfg with secrets masked, safe to include in a
// debug bundle or to log.
func Redacted(cfg node.Config) node.Config {
	r := cfg
	r.OrgKey = mask(r.OrgKey)
	r.AdminKey = mask(r.AdminKey)
	return r
}

func mask(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 4 {
		return "****"
	}
	return s[:2] + "****" + s[len(s)-2:]
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/settings/... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/settings/store.go internal/settings/store_test.go
git commit -m "feat: add EnclaveGuard's JSON settings store"
```

### Task 13: `.env` import

**Files:**
- Create: `internal/settings/envimport.go`
- Test: `internal/settings/envimport_test.go`

**Interfaces:**
- Consumes: `node.Config` (Task 1)
- Produces: `settings.ParseEnvFile(path string, base node.Config) (node.Config, error)`

- [ ] **Step 1: Write the failing test** — `internal/settings/envimport_test.go`:

```go
package settings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zashiron/office-space-node/internal/node"
)

func TestParseEnvFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "# comment\nOFFICE_SPACE_ORG_KEY=abc123\nOFFICE_SPACE_PORT=9999\n\nOFFICE_SPACE_MODE=branch\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := ParseEnvFile(path, node.Config{Port: 47825, MgmtPort: 47826})
	if err != nil {
		t.Fatalf("ParseEnvFile: %v", err)
	}
	if cfg.OrgKey != "abc123" {
		t.Fatalf("OrgKey = %q, want abc123", cfg.OrgKey)
	}
	if cfg.Port != 9999 {
		t.Fatalf("Port = %d, want 9999", cfg.Port)
	}
	if cfg.MgmtPort != 47826 {
		t.Fatalf("MgmtPort should keep the base value, got %d", cfg.MgmtPort)
	}
	if cfg.Mode != "branch" {
		t.Fatalf("Mode = %q, want branch", cfg.Mode)
	}
}

func TestParseEnvFile_MissingFile(t *testing.T) {
	if _, err := ParseEnvFile(filepath.Join(t.TempDir(), "nope.env"), node.Config{}); err == nil {
		t.Fatal("expected an error for a missing .env file")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/settings/... -run TestParseEnvFile -v`
Expected: FAIL — `ParseEnvFile` undefined.

- [ ] **Step 3: Write minimal implementation** — `internal/settings/envimport.go`:

```go
package settings

import (
	"bufio"
	"os"
	"strconv"
	"strings"

	"github.com/zashiron/office-space-node/internal/node"
)

// ParseEnvFile reads a .env file (same format run.ps1/run.sh already parse:
// KEY=VALUE lines, '#' comments, blank lines ignored) into a copy of base.
// Unrecognised keys are ignored; numeric fields that fail to parse keep
// their value from base.
func ParseEnvFile(path string, base node.Config) (node.Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return base, err
	}
	defer f.Close()

	cfg := base
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])

		switch key {
		case "OFFICE_SPACE_ORG_KEY":
			cfg.OrgKey = val
		case "OFFICE_SPACE_ADMIN_KEY":
			cfg.AdminKey = val
		case "OFFICE_SPACE_MODE":
			cfg.Mode = val
		case "OFFICE_SPACE_HOST":
			cfg.Host = val
		case "OFFICE_SPACE_PORT":
			if n, err := strconv.Atoi(val); err == nil {
				cfg.Port = n
			}
		case "OFFICE_SPACE_MGMT_PORT":
			if n, err := strconv.Atoi(val); err == nil {
				cfg.MgmtPort = n
			}
		case "OFFICE_SPACE_PRIMARY_URL":
			cfg.PrimaryURL = val
		case "OFFICE_SPACE_LICENSE_FILE":
			cfg.LicenseFile = val
		case "OFFICE_SPACE_NODE_ID_FILE":
			cfg.NodeIDFile = val
		case "OFFICE_SPACE_API_URL":
			cfg.APIURL = val
		}
	}
	return cfg, scanner.Err()
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/settings/... -v`
Expected: PASS (all of Task 12 and 13's tests).

- [ ] **Step 5: Commit**

```bash
git add internal/settings/envimport.go internal/settings/envimport_test.go
git commit -m "feat: import existing .env files into EnclaveGuard's settings store"
```

---

## Phase 3 — Utility packages

### Task 14: `internal/logring` — ring buffer for the live log viewer + debug bundle

**Files:**
- Create: `internal/logring/logring.go`
- Test: `internal/logring/logring_test.go`

**Interfaces:**
- Produces: `logring.New(capacity int) *Buffer`, `(*Buffer).Write([]byte) (int, error)` (implements `io.Writer`), `(*Buffer).Lines() []string`

- [ ] **Step 1: Write the failing test** — `internal/logring/logring_test.go`:

```go
package logring

import "testing"

func TestBufferKeepsMostRecentLines(t *testing.T) {
	b := New(3)
	for _, s := range []string{"a\n", "b\n", "c\n", "d\n"} {
		b.Write([]byte(s))
	}
	got := b.Lines()
	want := []string{"b", "c", "d"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestBufferHandlesPartialWrites(t *testing.T) {
	b := New(10)
	b.Write([]byte("hel"))
	b.Write([]byte("lo\nworld\n"))
	got := b.Lines()
	if len(got) != 2 || got[0] != "hello" || got[1] != "world" {
		t.Fatalf("got %v", got)
	}
}

func TestBufferEmptyInitially(t *testing.T) {
	b := New(5)
	if len(b.Lines()) != 0 {
		t.Fatal("expected no lines before any writes")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/logring/... -v`
Expected: FAIL — package doesn't exist yet.

- [ ] **Step 3: Write minimal implementation** — `internal/logring/logring.go`:

```go
package logring

import (
	"bytes"
	"sync"
)

// Buffer is a fixed-capacity, thread-safe log-line buffer implementing
// io.Writer, so it can sit alongside the existing stdout writer via
// io.MultiWriter(os.Stdout, buf) passed to log.SetOutput.
type Buffer struct {
	mu      sync.Mutex
	lines   []string
	cap     int
	pending []byte // partial line carried between Write calls
}

// New returns a Buffer retaining the most recent `capacity` lines.
func New(capacity int) *Buffer {
	return &Buffer{cap: capacity}
}

func (b *Buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = append(b.pending, p...)
	for {
		i := bytes.IndexByte(b.pending, '\n')
		if i < 0 {
			break
		}
		b.lines = append(b.lines, string(b.pending[:i]))
		b.pending = b.pending[i+1:]
		if len(b.lines) > b.cap {
			b.lines = b.lines[len(b.lines)-b.cap:]
		}
	}
	return len(p), nil
}

// Lines returns the retained lines, oldest first.
func (b *Buffer) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, len(b.lines))
	copy(out, b.lines)
	return out
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/logring/... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/logring/logring.go internal/logring/logring_test.go
git commit -m "feat: add ring-buffer log capture for EnclaveGuard's log viewer"
```

### Task 15: `internal/autostart` — Windows Run-key registration

**Files:**
- Create: `internal/autostart/autostart_windows.go`
- Test: `internal/autostart/autostart_windows_test.go`

**Interfaces:**
- Produces: `autostart.Enable() error`, `autostart.Disable() error`, `autostart.IsEnabled() bool`

- [ ] **Step 1:** Add the dependency:

```bash
go get golang.org/x/sys/windows/registry
```

- [ ] **Step 2: Write the failing test** — `internal/autostart/autostart_windows_test.go`:

```go
//go:build windows

package autostart

import "testing"

func TestEnableDisableRoundTrip(t *testing.T) {
	t.Cleanup(func() { _ = Disable() })

	if IsEnabled() {
		t.Skip("EnclaveGuard autostart is already enabled on this machine — skipping so the test doesn't clobber a real user setting")
	}
	if err := Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if !IsEnabled() {
		t.Fatal("expected IsEnabled() to be true after Enable()")
	}
	if err := Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if IsEnabled() {
		t.Fatal("expected IsEnabled() to be false after Disable()")
	}
}

func TestDisableWithoutPriorEnableIsNotAnError(t *testing.T) {
	_ = Disable() // ensure clean state
	if err := Disable(); err != nil {
		t.Fatalf("Disable on an already-disabled entry should not error: %v", err)
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `go test ./internal/autostart/... -v`
Expected: FAIL — package doesn't exist yet.

- [ ] **Step 4: Write minimal implementation** — `internal/autostart/autostart_windows.go`:

```go
//go:build windows

package autostart

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName  = "EnclaveGuard"
)

// Enable registers the current executable to launch at user login.
// EnclaveGuard always starts hidden to the tray regardless of how it's
// launched, so no extra flag is needed on the command line.
func Enable() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolving executable path: %w", err)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("opening Run key: %w", err)
	}
	defer k.Close()
	return k.SetStringValue(valueName, fmt.Sprintf(`"%s"`, exe))
}

// Disable removes the Run-key entry. Not an error if it was never set.
func Disable() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return nil
		}
		return fmt.Errorf("opening Run key: %w", err)
	}
	defer k.Close()
	if err := k.DeleteValue(valueName); err != nil && err != registry.ErrNotExist {
		return fmt.Errorf("deleting Run-key value: %w", err)
	}
	return nil
}

// IsEnabled reports whether the Run-key entry currently exists.
func IsEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(valueName)
	return err == nil
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `go test ./internal/autostart/... -v`
Expected: PASS (touches the real `HKCU\...\Run` key under the value name `EnclaveGuard`, cleans up after itself).

- [ ] **Step 6: Commit**

```bash
git add internal/autostart/autostart_windows.go internal/autostart/autostart_windows_test.go go.mod go.sum
git commit -m "feat: add Windows launch-on-login registration"
```

### Task 16: `internal/singleinstance` — mutex + named-pipe show-signal

Not unit-tested (real OS mutex/named-pipe behavior across processes) — verified in the Phase 7 manual QA checklist instead.

**Files:**
- Create: `internal/singleinstance/singleinstance_windows.go`

**Interfaces:**
- Produces: `singleinstance.Acquire() (bool, error)`, `singleinstance.ListenForShow(onShow func()) error`

- [ ] **Step 1:** Add the dependency:

```bash
go get github.com/Microsoft/go-winio
```

- [ ] **Step 2:** Write `internal/singleinstance/singleinstance_windows.go`:

```go
//go:build windows

package singleinstance

import (
	"fmt"
	"time"

	winio "github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

const (
	mutexName = `Global\EnclaveGuard`
	pipeName  = `\\.\pipe\EnclaveGuard-show`
)

// Acquire reports whether this process is the sole EnclaveGuard instance.
// If another instance already holds the mutex, Acquire signals it (via a
// named pipe) to show its window and returns false — the caller should exit
// immediately without starting the relay or the UI.
//
// On success, the underlying mutex handle is intentionally left open for
// the life of the process; Windows releases it automatically on exit.
func Acquire() (bool, error) {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return false, err
	}
	_, err = windows.CreateMutex(nil, false, name)
	if err != nil {
		return false, fmt.Errorf("CreateMutex: %w", err)
	}
	if windows.GetLastError() == windows.ERROR_ALREADY_EXISTS {
		signalShow()
		return false, nil
	}
	return true, nil
}

// ListenForShow starts a background listener for the "show window" signal
// from a duplicate instance and invokes onShow for every connection it
// receives. Call this once, after the singleton owner has finished startup.
func ListenForShow(onShow func()) error {
	l, err := winio.ListenPipe(pipeName, nil)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", pipeName, err)
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return // listener closed
			}
			conn.Close()
			onShow()
		}
	}()
	return nil
}

// signalShow connects to the running instance's named pipe and asks it to
// show its window. Best-effort — if the pipe isn't there yet (the other
// instance is mid-startup), it silently gives up; the user can click the
// tray icon themselves.
func signalShow() {
	d := 2 * time.Second
	conn, err := winio.DialPipe(pipeName, &d)
	if err != nil {
		return
	}
	conn.Close()
}
```

- [ ] **Step 3:** Verify it builds:

```bash
go build ./internal/singleinstance/...
```

Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add internal/singleinstance/singleinstance_windows.go go.mod go.sum
git commit -m "feat: add single-instance mutex + named-pipe show-signal"
```

### Task 17: `internal/notify` — Windows toast notifications

Thin wrapper, no automated test (verified manually — see Phase 7 QA checklist).

**Files:**
- Create: `internal/notify/notify_windows.go`

**Interfaces:**
- Produces: `notify.Show(title, message string)`

- [ ] **Step 1:** Add the dependency:

```bash
go get github.com/go-toast/toast
```

- [ ] **Step 2:** Write `internal/notify/notify_windows.go`:

```go
//go:build windows

package notify

import (
	"log"

	"github.com/go-toast/toast"
)

// Show fires a Windows toast notification. Failures are logged and
// swallowed — notifications are a nice-to-have and must never affect the
// relay's operation.
func Show(title, message string) {
	n := toast.Notification{
		AppID:   "EnclaveGuard",
		Title:   title,
		Message: message,
	}
	if err := n.Push(); err != nil {
		log.Printf("[notify] toast failed: %v", err)
	}
}
```

- [ ] **Step 3:** Verify it builds:

```bash
go build ./internal/notify/...
```

Expected: no errors.

- [ ] **Step 4: Commit**

```bash
git add internal/notify/notify_windows.go go.mod go.sum
git commit -m "feat: add Windows toast notification wrapper"
```

### Task 18: `internal/debugbundle` — export a redacted support bundle

**Files:**
- Create: `internal/debugbundle/debugbundle.go`
- Test: `internal/debugbundle/debugbundle_test.go`

**Interfaces:**
- Consumes: `node.Config`, `node.StatusSnapshot` (Tasks 1, 6)
- Produces: `debugbundle.Export(destPath string, cfg node.Config, redact func(node.Config) node.Config, status node.StatusSnapshot, logLines []string) error`

- [ ] **Step 1: Write the failing test** — `internal/debugbundle/debugbundle_test.go`:

```go
package debugbundle

import (
	"archive/zip"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zashiron/office-space-node/internal/node"
)

func TestExportProducesExpectedEntriesAndRedactsSecrets(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "bundle.zip")
	cfg := node.Config{OrgKey: "secret-key"}
	redact := func(c node.Config) node.Config { c.OrgKey = "REDACTED"; return c }
	status := node.StatusSnapshot{NodeId: "abc", Running: true}

	if err := Export(dest, cfg, redact, status, []string{"line one", "line two"}); err != nil {
		t.Fatalf("Export: %v", err)
	}

	zr, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatalf("opening produced zip: %v", err)
	}
	defer zr.Close()

	names := map[string]*zip.File{}
	for _, f := range zr.File {
		names[f.Name] = f
	}
	for _, want := range []string{"config.json", "status.json", "log.txt"} {
		if names[want] == nil {
			t.Fatalf("missing entry %q in bundle", want)
		}
	}

	rc, err := names["config.json"].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if strings.Contains(string(data), "secret-key") {
		t.Fatal("secret leaked into debug bundle")
	}
	if !strings.Contains(string(data), "REDACTED") {
		t.Fatal("expected the redacted value to be present")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/debugbundle/... -v`
Expected: FAIL — package doesn't exist yet.

- [ ] **Step 3: Write minimal implementation** — `internal/debugbundle/debugbundle.go`:

```go
package debugbundle

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/zashiron/office-space-node/internal/node"
)

// Export writes a zip to destPath containing the redacted config, a status
// snapshot, and the given log lines — everything support needs, nothing
// secret.
func Export(destPath string, cfg node.Config, redact func(node.Config) node.Config, status node.StatusSnapshot, logLines []string) error {
	f, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("creating %s: %w", destPath, err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	defer zw.Close()

	if err := writeJSONEntry(zw, "config.json", redact(cfg)); err != nil {
		return err
	}
	if err := writeJSONEntry(zw, "status.json", status); err != nil {
		return err
	}

	logW, err := zw.Create("log.txt")
	if err != nil {
		return err
	}
	header := fmt.Sprintf("EnclaveGuard debug bundle — generated %s\n\n", time.Now().Format(time.RFC3339))
	if _, err := logW.Write([]byte(header)); err != nil {
		return err
	}
	_, err = logW.Write([]byte(strings.Join(logLines, "\n")))
	return err
}

func writeJSONEntry(zw *zip.Writer, name string, v interface{}) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/debugbundle/... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/debugbundle/debugbundle.go internal/debugbundle/debugbundle_test.go
git commit -m "feat: add redacted debug bundle export"
```

---

## Phase 4 — Native tray/window mechanics (`internal/wintray`)

### Task 19: `PopupPosition` — the anchor-above-tray-icon calculator (pure function, thoroughly tested)

**Files:**
- Create: `internal/wintray/position.go`
- Test: `internal/wintray/position_test.go`

**Interfaces:**
- Produces: `type Rect struct{...}`, `type TaskbarEdge int` + constants `EdgeBottom/EdgeTop/EdgeLeft/EdgeRight`, `PopupPosition(workArea, monitorBounds Rect, edge TaskbarEdge, cursorX, cursorY, winW, winH int32) (x, y int32)`

- [ ] **Step 1: Write the failing test** — `internal/wintray/position_test.go`:

```go
//go:build windows

package wintray

import "testing"

func TestPopupPosition_BottomTaskbar_CentersOnCursor(t *testing.T) {
	work := Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}
	full := Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	x, y := PopupPosition(work, full, EdgeBottom, 1800, 1060, 380, 560)

	if y != work.Bottom-560 {
		t.Fatalf("y = %d, want window flush above taskbar at %d", y, work.Bottom-560)
	}
	wantX := int32(1800 - 380/2)
	if x != wantX {
		t.Fatalf("x = %d, want %d", x, wantX)
	}
}

func TestPopupPosition_ClampsToWorkArea(t *testing.T) {
	work := Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}
	full := Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	// Cursor near the right edge — the naive centered position would overflow.
	x, _ := PopupPosition(work, full, EdgeBottom, 1900, 1060, 380, 560)
	if x+380 > work.Right {
		t.Fatalf("x=%d overflows the work area (right=%d)", x, work.Right)
	}
	if x < work.Left {
		t.Fatalf("x=%d underflows the work area (left=%d)", x, work.Left)
	}
}

func TestPopupPosition_TopTaskbar(t *testing.T) {
	work := Rect{Left: 0, Top: 40, Right: 1920, Bottom: 1080}
	full := Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	_, y := PopupPosition(work, full, EdgeTop, 900, 20, 380, 560)
	if y != work.Top {
		t.Fatalf("y = %d, want flush against top taskbar at %d", y, work.Top)
	}
}

func TestPopupPosition_LeftTaskbar(t *testing.T) {
	work := Rect{Left: 60, Top: 0, Right: 1920, Bottom: 1080}
	full := Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	x, _ := PopupPosition(work, full, EdgeLeft, 30, 500, 380, 560)
	if x != work.Left {
		t.Fatalf("x = %d, want flush against left taskbar at %d", x, work.Left)
	}
}

func TestPopupPosition_RightTaskbar(t *testing.T) {
	work := Rect{Left: 0, Top: 0, Right: 1860, Bottom: 1080}
	full := Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	x, _ := PopupPosition(work, full, EdgeRight, 1890, 500, 380, 560)
	if x != work.Right-380 {
		t.Fatalf("x = %d, want flush against right taskbar at %d", x, work.Right-380)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/wintray/... -v`
Expected: FAIL — package doesn't exist yet.

- [ ] **Step 3: Write minimal implementation** — `internal/wintray/position.go`:

```go
//go:build windows

package wintray

// Rect mirrors a screen rectangle in pixels.
type Rect struct {
	Left, Top, Right, Bottom int32
}

// TaskbarEdge identifies which side of the monitor the taskbar occupies.
type TaskbarEdge int

const (
	EdgeBottom TaskbarEdge = iota
	EdgeTop
	EdgeLeft
	EdgeRight
)

// PopupPosition computes the top-left corner (x, y) to place a window of
// size (winW, winH) so the edge nearest the taskbar sits flush against the
// work-area boundary, centered on the cursor along the other axis, and
// fully clamped within the work area. workArea is the monitor's usable area
// (taskbar excluded); cursorX/cursorY is the click position that triggered
// the popup.
func PopupPosition(workArea, monitorBounds Rect, edge TaskbarEdge, cursorX, cursorY, winW, winH int32) (x, y int32) {
	switch edge {
	case EdgeTop:
		y = workArea.Top
	case EdgeLeft, EdgeRight:
		y = cursorY - winH/2
	default: // EdgeBottom
		y = workArea.Bottom - winH
	}

	switch edge {
	case EdgeLeft:
		x = workArea.Left
	case EdgeRight:
		x = workArea.Right - winW
	default: // EdgeTop, EdgeBottom
		x = cursorX - winW/2
	}

	if x < workArea.Left {
		x = workArea.Left
	}
	if x+winW > workArea.Right {
		x = workArea.Right - winW
	}
	if y < workArea.Top {
		y = workArea.Top
	}
	if y+winH > workArea.Bottom {
		y = workArea.Bottom - winH
	}
	return x, y
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/wintray/... -v`
Expected: PASS (all five position tests).

- [ ] **Step 5: Commit**

```bash
git add internal/wintray/position.go internal/wintray/position_test.go
git commit -m "feat: add tray-popup anchor position calculator"
```

### Task 20: Win32 syscall glue (not unit-tested — manual QA in Phase 7)

**Files:**
- Create: `internal/wintray/win32_windows.go`

**Interfaces:**
- Consumes: `Rect`, `TaskbarEdge` (Task 19)
- Produces: `wintray.CursorPos() (x, y int32)`, `wintray.WorkAreaAtCursor(x, y int32) (workArea, bounds Rect, edge TaskbarEdge)`, `wintray.MakeToolWindow(hwnd uintptr)`, `wintray.ForegroundWindow() uintptr`, `wintray.FindWindowByTitle(title string) uintptr`

- [ ] **Step 1:** Write `internal/wintray/win32_windows.go`:

```go
//go:build windows

package wintray

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procMonitorFromPoint    = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procFindWindowW         = user32.NewProc("FindWindowW")
)

const (
	gwlExStyle              = -20
	wsExToolWindow          = 0x00000080
	wsExAppWindow           = 0x00040000
	monitorDefaultToNearest = 2
)

type point struct{ X, Y int32 }

type monitorInfo struct {
	CbSize    uint32
	RcMonitor Rect
	RcWork    Rect
	DwFlags   uint32
}

// CursorPos returns the current screen cursor position.
func CursorPos() (x, y int32) {
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return pt.X, pt.Y
}

// WorkAreaAtCursor returns the work area and full bounds of the monitor
// under the given point, and the taskbar edge detected on that monitor.
func WorkAreaAtCursor(x, y int32) (workArea, bounds Rect, edge TaskbarEdge) {
	pt := point{X: x, Y: y}
	hMonitor, _, _ := procMonitorFromPoint.Call(uintptr(pt.X), uintptr(pt.Y), uintptr(monitorDefaultToNearest))

	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&mi)))

	edge = detectEdge(mi.RcWork, mi.RcMonitor)
	return mi.RcWork, mi.RcMonitor, edge
}

// detectEdge infers which side of the monitor the taskbar occupies by
// comparing the work area (taskbar excluded) to the full monitor bounds
// (taskbar included) — whichever side shrank is where the taskbar sits.
func detectEdge(work, full Rect) TaskbarEdge {
	switch {
	case work.Bottom < full.Bottom:
		return EdgeBottom
	case work.Top > full.Top:
		return EdgeTop
	case work.Left > full.Left:
		return EdgeLeft
	case work.Right < full.Right:
		return EdgeRight
	default:
		return EdgeBottom // no detectable taskbar — sane default
	}
}

// MakeToolWindow strips hwnd from the taskbar and Alt-Tab by setting
// WS_EX_TOOLWINDOW and clearing WS_EX_APPWINDOW on its extended style.
func MakeToolWindow(hwnd uintptr) {
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(gwlExStyle))
	newStyle := (style &^ uintptr(wsExAppWindow)) | uintptr(wsExToolWindow)
	procSetWindowLongPtrW.Call(hwnd, uintptr(gwlExStyle), newStyle)
}

// ForegroundWindow returns the handle of the currently focused window.
func ForegroundWindow() uintptr {
	h, _, _ := procGetForegroundWindow.Call()
	return h
}

// FindWindowByTitle returns the handle of the top-level window with the
// given exact title, or 0 if none is found.
func FindWindowByTitle(title string) uintptr {
	p, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	h, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(p)))
	return h
}
```

- [ ] **Step 2:** Verify it builds:

```bash
go build ./internal/wintray/...
go vet ./internal/wintray/...
```

Expected: no errors from either command.

- [ ] **Step 3: Commit**

```bash
git add internal/wintray/win32_windows.go
git commit -m "feat: add Win32 syscall glue for the tray-anchored popup window"
```

---

## Phase 5 — Wails app scaffold + bindings + tray wiring

### Task 21: Scaffold `cmd/enclaveguard` and integrate the Enclave icon assets

**Files:**
- Create: `cmd/enclaveguard/` (Wails scaffold, integrated into the existing module)
- Create: `cmd/enclaveguard/build/icon.ico` (copied from the Enclave icon pack)
- Modify: `.gitignore`

**Interfaces:** none yet (scaffolding only; `main.go`/`app.go` are rewritten in Tasks 22–24)

- [ ] **Step 1:** Scaffold a standalone Wails project in a scratch directory (Wails always generates its own `go.mod`; we only keep the parts we need):

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
wails init -n enclaveguard-scaffold -t react-ts -d /tmp
```

Expected: `/tmp/enclaveguard-scaffold/` is created with `frontend/`, `wails.json`, `main.go`, `app.go`, `go.mod`, `build/`.

- [ ] **Step 2:** Copy only the frontend and Wails project config into the real location, then discard the scratch directory:

```bash
mkdir -p cmd/enclaveguard
cp -r /tmp/enclaveguard-scaffold/frontend cmd/enclaveguard/frontend
cp /tmp/enclaveguard-scaffold/wails.json cmd/enclaveguard/wails.json
cp -r /tmp/enclaveguard-scaffold/build cmd/enclaveguard/build
rm -rf /tmp/enclaveguard-scaffold
```

- [ ] **Step 3:** Edit `cmd/enclaveguard/wails.json` — set the product name and output binary name to EnclaveGuard:

```json
{
  "$schema": "https://wails.io/schemas/config.v2.json",
  "name": "enclaveguard",
  "outputfilename": "EnclaveGuard",
  "frontend:install": "npm install",
  "frontend:build": "npm run build",
  "frontend:dev:watcher": "npm run dev",
  "frontend:dev:serverUrl": "auto",
  "author": {
    "name": "Zashiron"
  }
}
```

- [ ] **Step 4:** Replace `cmd/enclaveguard/build/icon.ico` with the real Enclave brand icon (already multi-resolution, per the design spec):

```bash
cp "C:/Users/nateg/Documents/Enclave-Icon-pack-3/1024x1024.ico" cmd/enclaveguard/build/icon.ico
```

- [ ] **Step 5:** Update `.gitignore` to exclude the frontend's generated artifacts and Wails' generated Go bindings (these are build outputs, not source):

Add to `.gitignore`:

```
# EnclaveGuard (Wails) build artifacts
cmd/enclaveguard/frontend/dist/
cmd/enclaveguard/frontend/node_modules/
cmd/enclaveguard/frontend/wailsjs/
cmd/enclaveguard/build/bin/
EnclaveGuard.exe
```

- [ ] **Step 6:** Install the frontend dependencies to confirm the scaffold is sound:

```bash
cd cmd/enclaveguard/frontend && npm install && cd ../../..
```

Expected: `npm install` completes without errors; `cmd/enclaveguard/frontend/node_modules/` exists.

- [ ] **Step 7:** Add the Wails runtime as a dependency of the existing module — `cmd/enclaveguard/main.go`, `app.go`, and `tray.go` (Tasks 22–24) import `github.com/wailsapp/wails/v2` and its `pkg/options`/`pkg/runtime` subpackages, so this needs to be in `go.mod` before those files can build:

```bash
go get github.com/wailsapp/wails/v2@v2.13.0
```

Expected: `go.mod`/`go.sum` gain the `wailsapp/wails/v2` requirement (and its transitive dependencies) with no errors.

- [ ] **Step 8: Commit**

```bash
git add cmd/enclaveguard/frontend/package.json cmd/enclaveguard/frontend/package-lock.json \
        cmd/enclaveguard/frontend/index.html cmd/enclaveguard/frontend/src \
        cmd/enclaveguard/frontend/tsconfig.json cmd/enclaveguard/frontend/vite.config.ts \
        cmd/enclaveguard/wails.json cmd/enclaveguard/build/icon.ico .gitignore \
        go.mod go.sum
git commit -m "chore: scaffold EnclaveGuard Wails project with Enclave branding"
```

(`node_modules/` and `dist/` are excluded by the `.gitignore` change in Step 5, so `git add` on the frontend directory only picks up source files.)

### Task 22: `App` — Wails-bound backend methods

**Files:**
- Create: `cmd/enclaveguard/app.go`

**Interfaces:**
- Consumes: `node.Manager`, `node.Config`, `node.StatusSnapshot`, `node.ConnectionInfo`, `node.UpdateCheckResult`, `node.Version` (Phase 1); `settings.Load/Save/Redacted/ParseEnvFile` (Phase 2); `logring.Buffer` (Task 14); `autostart.Enable/Disable/IsEnabled` (Task 15); `notify.Show` (Task 17); `debugbundle.Export` (Task 18)
- Produces: `NewApp() *App`, and every method below (each becomes `window.go.main.App.<Name>` on the frontend once Wails generates bindings)

- [ ] **Step 1:** Write `cmd/enclaveguard/app.go`:

```go
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/zashiron/office-space-node/internal/autostart"
	"github.com/zashiron/office-space-node/internal/debugbundle"
	"github.com/zashiron/office-space-node/internal/logring"
	"github.com/zashiron/office-space-node/internal/node"
	"github.com/zashiron/office-space-node/internal/notify"
	"github.com/zashiron/office-space-node/internal/settings"
)

// enclaveGuardPlatformKey is EnclaveGuard's own release platform key, kept
// distinct from the headless binary's "windows-amd64" so the releases API
// serves each binary its own build (see internal/node/update.go).
const enclaveGuardPlatformKey = "enclaveguard-windows-amd64"

// App is the Wails-bound backend. Every exported method here is callable
// from the frontend as window.go.main.App.<MethodName>(...).
type App struct {
	ctx     context.Context
	mgr     *node.Manager
	logs    *logring.Buffer
	lastCfg node.Config
}

func NewApp() *App {
	return &App{
		mgr:  node.NewManager(),
		logs: logring.New(2000),
	}
}

// startup is the Wails OnStartup hook.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	log.SetOutput(io.MultiWriter(os.Stdout, a.logs))
	a.mgr.OnEvent = a.handleEvent

	cfg, err := settings.Load()
	if err != nil {
		cfg = node.Config{
			Mode: "primary", Port: 47825, MgmtPort: 47826,
			APIURL: "https://zashiron.org", NodeIDFile: "node-id",
		}
	}
	cfg.PlatformKeyOverride = enclaveGuardPlatformKey
	cfg.Version = node.Version
	a.lastCfg = cfg
}

func (a *App) handleEvent(kind, message string) {
	notify.Show(kind, message)
	wailsRuntime.EventsEmit(a.ctx, "node:event", map[string]string{"kind": kind, "message": message})
}

// GetConfig returns the currently loaded settings.
func (a *App) GetConfig() node.Config { return a.lastCfg }

// SaveConfig persists cfg to disk. Does not apply it — call Restart to do that.
func (a *App) SaveConfig(cfg node.Config) error {
	if err := settings.Save(cfg); err != nil {
		return err
	}
	a.lastCfg = cfg
	return nil
}

// ImportEnvFile parses a .env file at path into the current config (without
// saving) and returns the merged result for the user to review before
// calling SaveConfig.
func (a *App) ImportEnvFile(path string) (node.Config, error) {
	return settings.ParseEnvFile(path, a.lastCfg)
}

// BrowseForEnvFile opens a native file picker and returns the chosen path,
// or "" if the user cancelled.
func (a *App) BrowseForEnvFile() (string, error) {
	return wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:   "Select a .env file to import",
		Filters: []wailsRuntime.FileFilter{{DisplayName: "Env files (*.env)", Pattern: "*.env"}},
	})
}

// Start brings the relay up using the last-saved config.
func (a *App) Start() error { return a.mgr.Start(a.lastCfg) }

// Stop brings the relay down.
func (a *App) Stop() error { return a.mgr.Stop() }

// Restart applies a.lastCfg by stopping and starting again.
func (a *App) Restart() error { return a.mgr.Restart(a.lastCfg) }

// Status returns a live snapshot for the Default/Advanced views.
func (a *App) Status() node.StatusSnapshot { return a.mgr.Status() }

// Connections returns the live connected-device list.
func (a *App) Connections() []node.ConnectionInfo { return a.mgr.Connections() }

// Kick force-disconnects a device.
func (a *App) Kick(deviceId string) bool { return a.mgr.Kick(deviceId) }

// CheckForUpdate checks for, and if found applies, a newer EnclaveGuard build.
func (a *App) CheckForUpdate() (node.UpdateCheckResult, error) { return a.mgr.CheckForUpdate() }

// LogLines returns the retained log ring buffer, oldest first.
func (a *App) LogLines() []string { return a.logs.Lines() }

// SetAutostart enables or disables launch-on-login.
func (a *App) SetAutostart(enabled bool) error {
	if enabled {
		return autostart.Enable()
	}
	return autostart.Disable()
}

// AutostartEnabled reports the current launch-on-login state.
func (a *App) AutostartEnabled() bool { return autostart.IsEnabled() }

// ExportDebugBundle writes a zip with redacted config + logs + status to a
// user-chosen location and returns the path, or "" if the user cancelled.
func (a *App) ExportDebugBundle() (string, error) {
	dest, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "Export debug bundle",
		DefaultFilename: fmt.Sprintf("enclaveguard-debug-%s.zip", time.Now().Format("2006-01-02-150405")),
	})
	if err != nil || dest == "" {
		return "", err
	}
	if err := debugbundle.Export(dest, a.lastCfg, settings.Redacted, a.mgr.Status(), a.logs.Lines()); err != nil {
		return "", err
	}
	return dest, nil
}
```

- [ ] **Step 2:** This file can't build standalone yet (it's part of `package main` in `cmd/enclaveguard`, which needs `main.go` from Task 24 to compile as a whole). Confirm it at least type-checks in isolation for now:

```bash
gofmt -l cmd/enclaveguard/app.go
```

Expected: no output.

- [ ] **Step 3: Commit**

```bash
git add cmd/enclaveguard/app.go
git commit -m "feat: add EnclaveGuard's Wails-bound App methods"
```

### Task 23: Tray icon + click-away poller

**Files:**
- Create: `cmd/enclaveguard/tray.go`

**Interfaces:**
- Consumes: `wintray.CursorPos/WorkAreaAtCursor/PopupPosition/ForegroundWindow` (Phase 4)
- Produces: `setupTray(ctx, icon []byte, hwnd uintptr)`, `showPopup(ctx, hwnd uintptr)`

- [ ] **Step 1:** Add the tray dependency:

```bash
go get github.com/energye/systray
```

- [ ] **Step 2:** Write `cmd/enclaveguard/tray.go`:

```go
package main

import (
	"context"
	"time"

	"github.com/energye/systray"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/zashiron/office-space-node/internal/wintray"
)

// popupWidth/popupHeight must match the Width/Height set on the Wails
// window in main.go (Task 24) — they're needed here purely for the
// position calculation, since Wails doesn't expose the live window size.
const (
	popupWidth  = 380
	popupHeight = 560
)

// setupTray wires the tray icon: left-click shows the popup anchored above
// the icon; the menu offers Quit. Intended as the onReady callback passed
// to systray.Run.
func setupTray(ctx context.Context, icon []byte, hwnd uintptr) func() {
	return func() {
		systray.SetIcon(icon)
		systray.SetTooltip("EnclaveGuard")

		mQuit := systray.AddMenuItem("Quit EnclaveGuard", "Stop the relay and exit")
		go func() {
			<-mQuit.ClickedCh
			wailsRuntime.Quit(ctx)
		}()

		systray.SetOnClick(func(menu systray.IMenu) {
			showPopup(ctx, hwnd)
		})
	}
}

// showPopup positions the (already-created, currently hidden) main window
// just above the tray icon, shows it, and starts the click-away poller.
func showPopup(ctx context.Context, hwnd uintptr) {
	cx, cy := wintray.CursorPos()
	workArea, bounds, edge := wintray.WorkAreaAtCursor(cx, cy)
	x, y := wintray.PopupPosition(workArea, bounds, edge, cx, cy, popupWidth, popupHeight)

	wailsRuntime.WindowSetPosition(ctx, int(x), int(y))
	wailsRuntime.WindowShow(ctx)
	go pollClickAway(ctx, hwnd)
}

// pollClickAway hides the window the moment OS focus leaves it. Wails v2
// has no native blur event on Windows, so this polls GetForegroundWindow —
// cheap, and it only runs while the popup is visible.
func pollClickAway(ctx context.Context, hwnd uintptr) {
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		if wintray.ForegroundWindow() != hwnd {
			wailsRuntime.WindowHide(ctx)
			return
		}
	}
}
```

- [ ] **Step 3: Commit**

```bash
git add cmd/enclaveguard/tray.go go.mod go.sum
git commit -m "feat: wire tray icon click-to-show and click-away-to-dismiss"
```

### Task 24: `main.go` — Wails wiring + single-instance gate

**Files:**
- Create: `cmd/enclaveguard/main.go`

**Interfaces:**
- Consumes: everything from Tasks 21–23, plus `singleinstance.Acquire/ListenForShow` (Task 16)

- [ ] **Step 1:** Write `cmd/enclaveguard/main.go`:

```go
package main

import (
	"context"
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/energye/systray"

	"github.com/zashiron/office-space-node/internal/singleinstance"
	"github.com/zashiron/office-space-node/internal/wintray"
)

//go:embed frontend/dist
var assets embed.FS

//go:embed build/icon.ico
var trayIcon []byte

const windowTitle = "EnclaveGuard"

func main() {
	ok, err := singleinstance.Acquire()
	if err != nil {
		log.Fatalf("single-instance check failed: %v", err)
	}
	if !ok {
		return // another instance is running and has been signaled to show itself
	}

	app := NewApp()
	var hwnd uintptr

	err = wails.Run(&options.App{
		Title:            windowTitle,
		Width:            popupWidth,
		Height:           popupHeight,
		Frameless:        true,
		StartHidden:      true,
		DisableResize:    true,
		AlwaysOnTop:      true,
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		Assets:           assets,
		OnStartup:        app.startup,
		OnDomReady: func(ctx context.Context) {
			hwnd = wintray.FindWindowByTitle(windowTitle)
			wintray.MakeToolWindow(hwnd)
			_ = singleinstance.ListenForShow(func() { showPopup(ctx, hwnd) })
			go systray.Run(setupTray(ctx, trayIcon, hwnd), func() {})
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		log.Fatalf("wails run: %v", err)
	}
}
```

- [ ] **Step 2:** Build the frontend once (produces `frontend/dist`, which the `//go:embed` directive requires to exist) and then build the whole EnclaveGuard binary:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
cd cmd/enclaveguard/frontend && npm run build && cd ../../..
wails build -d -o EnclaveGuard.exe
```

(`-d` for a dev/debug build during this task; the release build with the version ldflags is wired up in Task 32.) Expected: `cmd/enclaveguard/build/bin/EnclaveGuard.exe` is produced with no build errors.

- [ ] **Step 3:** Manually launch it once to confirm the process starts and exits cleanly (full interactive tray/popup verification is Task 33's QA checklist, since it needs a human clicking the tray icon):

```bash
"cmd/enclaveguard/build/bin/EnclaveGuard.exe" &
sleep 2
tasklist | grep -i enclaveguard
taskkill //IM EnclaveGuard.exe //F
```

Expected: the process appears in `tasklist` while running, and `taskkill` succeeds — confirms it starts and can be killed cleanly without immediately crashing.

- [ ] **Step 4: Commit**

```bash
git add cmd/enclaveguard/main.go
git commit -m "feat: wire EnclaveGuard's Wails entrypoint and single-instance gate"
```

---

## Phase 6 — Frontend UI (React + Tailwind, Enclave branding)

### Task 25: Tailwind setup + Enclave brand tokens

**Files:**
- Modify: `cmd/enclaveguard/frontend/package.json` (add devDependencies)
- Create: `cmd/enclaveguard/frontend/tailwind.config.js`
- Create: `cmd/enclaveguard/frontend/postcss.config.js`
- Modify: `cmd/enclaveguard/frontend/src/main.tsx`
- Create: `cmd/enclaveguard/frontend/src/theme.css`

- [ ] **Step 1:** Install Tailwind:

```bash
cd cmd/enclaveguard/frontend
npm install -D tailwindcss postcss autoprefixer
cd ../../..
```

- [ ] **Step 2:** Write `cmd/enclaveguard/frontend/tailwind.config.js`:

```js
/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{js,ts,jsx,tsx}'],
  theme: {
    extend: {
      colors: {
        enclave: {
          bg: '#070d1a',
          surface: '#111a2e',
          light: '#f2f4f8',
          accent: '#ff6b1a',
          muted: '#9099ad',
        },
      },
    },
  },
  plugins: [],
}
```

- [ ] **Step 3:** Write `cmd/enclaveguard/frontend/postcss.config.js`:

```js
export default {
  plugins: {
    tailwindcss: {},
    autoprefixer: {},
  },
}
```

- [ ] **Step 4:** Write `cmd/enclaveguard/frontend/src/theme.css`:

```css
@tailwind base;
@tailwind components;
@tailwind utilities;

html, body, #root {
  height: 100%;
  margin: 0;
  background: transparent;
  overflow: hidden;
}

#root {
  border-radius: 14px;
  overflow: hidden;
  box-shadow: 0 8px 32px rgba(0, 0, 0, 0.45);
}
```

- [ ] **Step 5:** Edit `cmd/enclaveguard/frontend/src/main.tsx` to import it (replace whatever CSS import the scaffold generated with this one):

```tsx
import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import './theme.css'

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>
)
```

- [ ] **Step 6:** Verify the frontend still builds:

```bash
cd cmd/enclaveguard/frontend && npm run build && cd ../../..
```

Expected: build succeeds, `dist/` contains the compiled assets.

- [ ] **Step 7: Commit**

```bash
git add cmd/enclaveguard/frontend/package.json cmd/enclaveguard/frontend/package-lock.json \
        cmd/enclaveguard/frontend/tailwind.config.js cmd/enclaveguard/frontend/postcss.config.js \
        cmd/enclaveguard/frontend/src/theme.css cmd/enclaveguard/frontend/src/main.tsx
git commit -m "feat: add Tailwind with Enclave brand color tokens"
```

### Task 26: `lib/bindings.ts` — typed wrapper over the Wails-generated Go bindings

**Files:**
- Create: `cmd/enclaveguard/frontend/src/lib/bindings.ts`

**Interfaces:**
- Consumes: Wails-autogenerated `wailsjs/go/main/App` and `wailsjs/runtime/runtime` (produced by `wails build`/`wails dev` from the `App` struct in Task 22 — regenerated automatically, not hand-written)
- Produces: `Config`, `StatusSnapshot`, `ConnectionInfo`, `UpdateCheckResult` types, and one typed function per `App` method, plus `onNodeEvent`

- [ ] **Step 1:** Generate the Wails bindings once so the import path exists:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
wails generate module
```

Run from `cmd/enclaveguard/`. Expected: `cmd/enclaveguard/frontend/wailsjs/go/main/App.js` (+ `.d.ts`) and `cmd/enclaveguard/frontend/wailsjs/runtime/` are generated.

- [ ] **Step 2:** Write `cmd/enclaveguard/frontend/src/lib/bindings.ts`:

```ts
import * as GoApp from '../../wailsjs/go/main/App'
import { EventsOn } from '../../wailsjs/runtime/runtime'

export type Config = {
  OrgKey: string
  AdminKey: string
  Mode: string
  PrimaryURL: string
  Host: string
  Port: number
  MgmtPort: number
  APIURL: string
  LicenseFile: string
  NodeIDFile: string
  Version: string
  PlatformKeyOverride: string
}

export type StatusSnapshot = {
  running: boolean
  nodeId: string
  mode: string
  version: string
  host: string
  port: number
  mgmtPort: number
  uptimeSeconds: number
  connectedDevices: number
  licensePlan: string
  licenseOrgName: string
  lastError?: string
}

export type ConnectionInfo = {
  device_id: string
  platform: string
  name: string
  connected_at: string
}

export type UpdateCheckResult = {
  currentVersion: string
  latestVersion: string
  updateAvailable: boolean
}

export const getConfig = GoApp.GetConfig as () => Promise<Config>
export const saveConfig = GoApp.SaveConfig as (cfg: Config) => Promise<void>
export const importEnvFile = GoApp.ImportEnvFile as (path: string) => Promise<Config>
export const browseForEnvFile = GoApp.BrowseForEnvFile as () => Promise<string>
export const start = GoApp.Start as () => Promise<void>
export const stop = GoApp.Stop as () => Promise<void>
export const restart = GoApp.Restart as () => Promise<void>
export const status = GoApp.Status as () => Promise<StatusSnapshot>
export const connections = GoApp.Connections as () => Promise<ConnectionInfo[]>
export const kick = GoApp.Kick as (deviceId: string) => Promise<boolean>
export const checkForUpdate = GoApp.CheckForUpdate as () => Promise<UpdateCheckResult>
export const logLines = GoApp.LogLines as () => Promise<string[]>
export const setAutostart = GoApp.SetAutostart as (enabled: boolean) => Promise<void>
export const autostartEnabled = GoApp.AutostartEnabled as () => Promise<boolean>
export const exportDebugBundle = GoApp.ExportDebugBundle as () => Promise<string>

export function onNodeEvent(handler: (kind: string, message: string) => void) {
  EventsOn('node:event', (payload: { kind: string; message: string }) => {
    handler(payload.kind, payload.message)
  })
}
```

- [ ] **Step 3:** Verify TypeScript compiles:

```bash
cd cmd/enclaveguard/frontend && npx tsc --noEmit && cd ../../..
```

Expected: no type errors (existing scaffold components that reference the old default `App.tsx` will be replaced in Task 27, so this may still show errors from those files until then — re-run this check again at the end of Task 27).

- [ ] **Step 4: Commit**

```bash
git add cmd/enclaveguard/frontend/src/lib/bindings.ts
git commit -m "feat: add typed bindings wrapper over the Wails-generated Go API"
```

(Note: the `go.mod`/`go.sum` update for `wailsapp/wails/v2` itself was already committed in Task 21, Step 8 — this commit is frontend-only.)

### Task 27: `App.tsx` shell + `DefaultView.tsx`

**Files:**
- Modify: `cmd/enclaveguard/frontend/src/App.tsx` (replace scaffold content)
- Create: `cmd/enclaveguard/frontend/src/views/DefaultView.tsx`

**Interfaces:**
- Consumes: `status`, `onNodeEvent`, `StatusSnapshot`, `start`, `stop` from `lib/bindings.ts` (Task 26)

- [ ] **Step 1:** Replace `cmd/enclaveguard/frontend/src/App.tsx`:

```tsx
import { useEffect, useState } from 'react'
import DefaultView from './views/DefaultView'
import AdvancedView from './views/AdvancedView'
import { status, onNodeEvent, StatusSnapshot } from './lib/bindings'

export default function App() {
  const [view, setView] = useState<'default' | 'advanced'>('default')
  const [snapshot, setSnapshot] = useState<StatusSnapshot | null>(null)
  const [toast, setToast] = useState<string | null>(null)

  useEffect(() => {
    const poll = () => status().then(setSnapshot).catch(() => {})
    poll()
    const id = setInterval(poll, 2000)
    onNodeEvent((_kind, message) => {
      setToast(message)
      setTimeout(() => setToast(null), 4000)
    })
    return () => clearInterval(id)
  }, [])

  return (
    <div className="h-full flex flex-col bg-enclave-bg text-enclave-light font-sans text-sm">
      <header className="flex items-center justify-between px-4 py-3 border-b border-white/10">
        <span className="font-semibold tracking-wide">Enclave</span>
        <button
          className="text-xs text-enclave-muted hover:text-enclave-accent"
          onClick={() => setView(view === 'default' ? 'advanced' : 'default')}
        >
          {view === 'default' ? 'Advanced' : 'Back'}
        </button>
      </header>

      {toast && (
        <div className="mx-4 mt-2 rounded-md bg-enclave-surface px-3 py-2 text-xs border border-enclave-accent/40">
          {toast}
        </div>
      )}

      <main className="flex-1 overflow-y-auto">
        {view === 'default' ? (
          <DefaultView snapshot={snapshot} onAdvanced={() => setView('advanced')} />
        ) : (
          <AdvancedView snapshot={snapshot} />
        )}
      </main>
    </div>
  )
}
```

- [ ] **Step 2:** Create `cmd/enclaveguard/frontend/src/views/DefaultView.tsx`:

```tsx
import { StatusSnapshot, start, stop } from '../lib/bindings'

export default function DefaultView({
  snapshot,
  onAdvanced,
}: {
  snapshot: StatusSnapshot | null
  onAdvanced: () => void
}) {
  const running = snapshot?.running ?? false

  return (
    <div className="p-5 flex flex-col items-center gap-4">
      <div
        className="w-24 h-24 rounded-full flex items-center justify-center border-2"
        style={{ borderColor: running ? '#ff6b1a' : '#3a4358' }}
      >
        <span className="text-xs uppercase tracking-wider text-enclave-muted">
          {running ? 'Online' : 'Offline'}
        </span>
      </div>

      <button
        className="w-full rounded-md py-2 font-medium bg-enclave-accent text-enclave-bg hover:opacity-90"
        onClick={() => (running ? stop() : start())}
      >
        {running ? 'Stop relay' : 'Start relay'}
      </button>

      <div className="w-full rounded-md bg-enclave-surface p-3 text-xs space-y-1">
        <Row label="Mode" value={snapshot?.mode || '—'} />
        <Row label="Host" value={snapshot?.host || '—'} />
        <Row label="Connected devices" value={String(snapshot?.connectedDevices ?? 0)} />
        <Row label="Plan" value={snapshot?.licensePlan || '—'} />
      </div>

      {snapshot?.lastError && (
        <div className="w-full rounded-md bg-red-950/60 border border-red-500/40 p-2 text-xs text-red-300">
          {snapshot.lastError}
        </div>
      )}

      <button className="text-xs text-enclave-muted hover:text-enclave-accent" onClick={onAdvanced}>
        Advanced view →
      </button>
    </div>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex justify-between">
      <span className="text-enclave-muted">{label}</span>
      <span>{value}</span>
    </div>
  )
}
```

`AdvancedView.tsx` is referenced here but implemented across Tasks 28–31; add a temporary placeholder now so the app compiles:

`cmd/enclaveguard/frontend/src/views/AdvancedView.tsx` (temporary — replaced fully in Task 31):

```tsx
import { StatusSnapshot } from '../lib/bindings'

export default function AdvancedView({ snapshot }: { snapshot: StatusSnapshot | null }) {
  return <div className="p-4 text-xs text-enclave-muted">Advanced view coming up in Task 31…</div>
}
```

- [ ] **Step 3:** Verify the frontend builds and type-checks end to end:

```bash
cd cmd/enclaveguard/frontend
npx tsc --noEmit
npm run build
cd ../../..
```

Expected: no type errors, build succeeds.

- [ ] **Step 4: Commit**

```bash
git add cmd/enclaveguard/frontend/src/App.tsx cmd/enclaveguard/frontend/src/views/DefaultView.tsx \
        cmd/enclaveguard/frontend/src/views/AdvancedView.tsx
git commit -m "feat: add App shell and Default view"
```

### Task 28: `SettingsPanel.tsx` — full config editor

**Files:**
- Create: `cmd/enclaveguard/frontend/src/views/SettingsPanel.tsx`

**Interfaces:**
- Consumes: `Config`, `getConfig`, `saveConfig`, `restart`, `browseForEnvFile`, `importEnvFile` from `lib/bindings.ts` (Task 26)

- [ ] **Step 1:** Write `cmd/enclaveguard/frontend/src/views/SettingsPanel.tsx`:

```tsx
import { useEffect, useState } from 'react'
import {
  Config, getConfig, saveConfig, restart, browseForEnvFile, importEnvFile,
} from '../lib/bindings'

const FIELDS: { key: keyof Config; label: string; secret?: boolean }[] = [
  { key: 'OrgKey', label: 'Org key', secret: true },
  { key: 'AdminKey', label: 'Admin key', secret: true },
  { key: 'Mode', label: 'Mode (primary/branch)' },
  { key: 'Host', label: 'Host' },
  { key: 'Port', label: 'Port' },
  { key: 'MgmtPort', label: 'Management port' },
  { key: 'PrimaryURL', label: 'Primary URL (branch mode)' },
  { key: 'LicenseFile', label: 'License file (air-gapped)' },
  { key: 'NodeIDFile', label: 'Node-ID file' },
  { key: 'APIURL', label: 'API URL' },
]

export default function SettingsPanel() {
  const [cfg, setCfg] = useState<Config | null>(null)
  const [dirty, setDirty] = useState(false)
  const [status, setStatus] = useState('')

  useEffect(() => {
    getConfig().then(setCfg)
  }, [])

  if (!cfg) return <p className="text-enclave-muted text-xs">Loading…</p>

  const update = (key: keyof Config, value: string) => {
    const next = { ...cfg, [key]: key === 'Port' || key === 'MgmtPort' ? Number(value) : value }
    setCfg(next)
    setDirty(true)
  }

  const onSave = async () => {
    await saveConfig(cfg)
    setDirty(false)
    setStatus('Saved. Restart to apply.')
  }

  const onImport = async () => {
    const path = await browseForEnvFile()
    if (!path) return
    const merged = await importEnvFile(path)
    setCfg(merged)
    setDirty(true)
    setStatus(`Imported ${path} — review and Save.`)
  }

  return (
    <div className="space-y-3 text-xs">
      {FIELDS.map((f) => (
        <label key={f.key} className="block">
          <span className="text-enclave-muted">{f.label}</span>
          <input
            type={f.secret ? 'password' : 'text'}
            className="mt-1 w-full rounded bg-enclave-surface border border-white/10 px-2 py-1 text-enclave-light focus:border-enclave-accent outline-none"
            value={String(cfg[f.key] ?? '')}
            onChange={(e) => update(f.key, e.target.value)}
          />
        </label>
      ))}

      <div className="flex gap-2 pt-2">
        <button className="flex-1 rounded bg-enclave-accent text-enclave-bg py-1.5 font-medium" onClick={onSave}>
          Save
        </button>
        <button className="flex-1 rounded bg-enclave-surface border border-white/10 py-1.5" onClick={() => restart()}>
          Restart to apply
        </button>
      </div>
      <button className="w-full rounded border border-white/10 py-1.5 text-enclave-muted" onClick={onImport}>
        Import .env…
      </button>
      {status && <p className="text-enclave-accent">{status}</p>}
      {dirty && <p className="text-enclave-muted">Unsaved changes.</p>}
    </div>
  )
}
```

- [ ] **Step 2:** Verify types:

```bash
cd cmd/enclaveguard/frontend && npx tsc --noEmit && cd ../../..
```

Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add cmd/enclaveguard/frontend/src/views/SettingsPanel.tsx
git commit -m "feat: add full config editor to EnclaveGuard's Advanced view"
```

### Task 29: `ConnectionsTable.tsx`

**Files:**
- Create: `cmd/enclaveguard/frontend/src/views/ConnectionsTable.tsx`

**Interfaces:**
- Consumes: `connections`, `kick`, `ConnectionInfo` from `lib/bindings.ts` (Task 26)

- [ ] **Step 1:** Write `cmd/enclaveguard/frontend/src/views/ConnectionsTable.tsx`:

```tsx
import { useEffect, useState } from 'react'
import { connections, kick, ConnectionInfo } from '../lib/bindings'

export default function ConnectionsTable() {
  const [rows, setRows] = useState<ConnectionInfo[]>([])

  useEffect(() => {
    const poll = () => connections().then(setRows).catch(() => {})
    poll()
    const id = setInterval(poll, 3000)
    return () => clearInterval(id)
  }, [])

  if (rows.length === 0) {
    return <p className="text-enclave-muted text-xs">No devices connected.</p>
  }

  return (
    <table className="w-full text-xs">
      <thead>
        <tr className="text-enclave-muted text-left">
          <th className="pb-1">Device</th>
          <th className="pb-1">Platform</th>
          <th className="pb-1"></th>
        </tr>
      </thead>
      <tbody>
        {rows.map((r) => (
          <tr key={r.device_id} className="border-t border-white/5">
            <td className="py-1">{r.name || r.device_id}</td>
            <td className="py-1">{r.platform}</td>
            <td className="py-1 text-right">
              <button
                className="text-red-400 hover:text-red-300"
                onClick={() => kick(r.device_id).then(() => connections().then(setRows))}
              >
                Kick
              </button>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
```

- [ ] **Step 2:** Verify types:

```bash
cd cmd/enclaveguard/frontend && npx tsc --noEmit && cd ../../..
```

Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add cmd/enclaveguard/frontend/src/views/ConnectionsTable.tsx
git commit -m "feat: add connections table with per-device kick"
```

### Task 30: `LogViewer.tsx`

**Files:**
- Create: `cmd/enclaveguard/frontend/src/views/LogViewer.tsx`

**Interfaces:**
- Consumes: `logLines` from `lib/bindings.ts` (Task 26)

- [ ] **Step 1:** Write `cmd/enclaveguard/frontend/src/views/LogViewer.tsx`:

```tsx
import { useEffect, useRef, useState } from 'react'
import { logLines } from '../lib/bindings'

export default function LogViewer() {
  const [lines, setLines] = useState<string[]>([])
  const bottomRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const poll = () => logLines().then(setLines).catch(() => {})
    poll()
    const id = setInterval(poll, 1500)
    return () => clearInterval(id)
  }, [])

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: 'end' })
  }, [lines])

  return (
    <div className="h-full overflow-y-auto font-mono text-[11px] text-enclave-muted whitespace-pre-wrap">
      {lines.map((l, i) => (
        <div key={i}>{l}</div>
      ))}
      <div ref={bottomRef} />
    </div>
  )
}
```

- [ ] **Step 2:** Verify types:

```bash
cd cmd/enclaveguard/frontend && npx tsc --noEmit && cd ../../..
```

Expected: no errors.

- [ ] **Step 3: Commit**

```bash
git add cmd/enclaveguard/frontend/src/views/LogViewer.tsx
git commit -m "feat: add live log viewer pane"
```

### Task 31: `UtilitiesPanel.tsx` + wire the real `AdvancedView.tsx`

**Files:**
- Create: `cmd/enclaveguard/frontend/src/views/UtilitiesPanel.tsx`
- Modify: `cmd/enclaveguard/frontend/src/views/AdvancedView.tsx` (replace the Task 27 placeholder)

**Interfaces:**
- Consumes: `autostartEnabled`, `setAutostart`, `checkForUpdate`, `exportDebugBundle` from `lib/bindings.ts` (Task 26); `SettingsPanel`, `ConnectionsTable`, `LogViewer` (Tasks 28–30)

- [ ] **Step 1:** Write `cmd/enclaveguard/frontend/src/views/UtilitiesPanel.tsx`:

```tsx
import { useEffect, useState } from 'react'
import {
  StatusSnapshot, autostartEnabled, setAutostart, checkForUpdate, exportDebugBundle,
} from '../lib/bindings'

export default function UtilitiesPanel({ snapshot }: { snapshot: StatusSnapshot | null }) {
  const [autostart, setAutostartState] = useState(false)
  const [updateMsg, setUpdateMsg] = useState('')
  const [bundlePath, setBundlePath] = useState('')

  useEffect(() => {
    autostartEnabled().then(setAutostartState)
  }, [])

  const toggleAutostart = async () => {
    const next = !autostart
    await setAutostart(next)
    setAutostartState(next)
  }

  const onCheckUpdate = async () => {
    setUpdateMsg('Checking…')
    try {
      const res = await checkForUpdate()
      setUpdateMsg(res.updateAvailable ? `Updating to ${res.latestVersion}…` : `Up to date (${res.currentVersion}).`)
    } catch (e) {
      setUpdateMsg(`Check failed: ${e}`)
    }
  }

  const onExportBundle = async () => {
    const path = await exportDebugBundle()
    setBundlePath(path || '')
  }

  return (
    <div className="space-y-4 text-xs">
      <label className="flex items-center justify-between">
        <span>Launch on Windows login</span>
        <input type="checkbox" checked={autostart} onChange={toggleAutostart} />
      </label>

      <div>
        <button className="w-full rounded bg-enclave-surface border border-white/10 py-1.5" onClick={onCheckUpdate}>
          Check for updates
        </button>
        {updateMsg && <p className="mt-1 text-enclave-muted">{updateMsg}</p>}
      </div>

      <div>
        <button className="w-full rounded bg-enclave-surface border border-white/10 py-1.5" onClick={onExportBundle}>
          Export debug bundle
        </button>
        {bundlePath && <p className="mt-1 text-enclave-muted">Saved to {bundlePath}</p>}
      </div>

      <p className="text-enclave-muted">
        EnclaveGuard {snapshot?.version || ''} · node {snapshot?.nodeId?.slice(0, 8) || '—'}
      </p>
    </div>
  )
}
```

- [ ] **Step 2:** Replace `cmd/enclaveguard/frontend/src/views/AdvancedView.tsx` in full:

```tsx
import { useState } from 'react'
import { StatusSnapshot } from '../lib/bindings'
import SettingsPanel from './SettingsPanel'
import ConnectionsTable from './ConnectionsTable'
import LogViewer from './LogViewer'
import UtilitiesPanel from './UtilitiesPanel'

type Tab = 'settings' | 'connections' | 'logs' | 'utilities'

export default function AdvancedView({ snapshot }: { snapshot: StatusSnapshot | null }) {
  const [tab, setTab] = useState<Tab>('settings')

  const tabs: { key: Tab; label: string }[] = [
    { key: 'settings', label: 'Settings' },
    { key: 'connections', label: 'Connections' },
    { key: 'logs', label: 'Logs' },
    { key: 'utilities', label: 'Utilities' },
  ]

  return (
    <div className="flex flex-col h-full">
      <nav className="flex border-b border-white/10">
        {tabs.map((t) => (
          <button
            key={t.key}
            className={`flex-1 py-2 text-xs ${
              tab === t.key ? 'text-enclave-accent border-b-2 border-enclave-accent' : 'text-enclave-muted'
            }`}
            onClick={() => setTab(t.key)}
          >
            {t.label}
          </button>
        ))}
      </nav>
      <div className="flex-1 overflow-y-auto p-4">
        {tab === 'settings' && <SettingsPanel />}
        {tab === 'connections' && <ConnectionsTable />}
        {tab === 'logs' && <LogViewer />}
        {tab === 'utilities' && <UtilitiesPanel snapshot={snapshot} />}
      </div>
    </div>
  )
}
```

- [ ] **Step 3:** Verify the full frontend type-checks and builds:

```bash
cd cmd/enclaveguard/frontend
npx tsc --noEmit
npm run build
cd ../../..
```

Expected: no type errors, build succeeds.

- [ ] **Step 4:** Rebuild the full EnclaveGuard binary end to end:

```bash
export PATH="$PATH:$(go env GOPATH)/bin"
cd cmd/enclaveguard && wails build -d -o EnclaveGuard.exe && cd ../..
```

Expected: builds successfully; `cmd/enclaveguard/build/bin/EnclaveGuard.exe` exists.

- [ ] **Step 5: Commit**

```bash
git add cmd/enclaveguard/frontend/src/views/UtilitiesPanel.tsx cmd/enclaveguard/frontend/src/views/AdvancedView.tsx
git commit -m "feat: wire Settings/Connections/Logs/Utilities into the Advanced view"
```

---

## Phase 7 — Build/packaging integration + manual QA

### Task 32: Add an `enclaveguard` build target

**Files:**
- Modify: `Makefile`
- Modify: `build.ps1`

- [ ] **Step 1:** Add a new target to `Makefile`, after the existing `sign-license` target:

```makefile
# ── Build EnclaveGuard (Windows GUI variant) ─────────────────────────────────
enclaveguard:
	@mkdir -p $(DIST)
	cd cmd/enclaveguard/frontend && npm install && npm run build && cd ../../..
	cd cmd/enclaveguard && wails build $(LDFLAGS) -o EnclaveGuard.exe -platform windows/amd64
	cp cmd/enclaveguard/build/bin/EnclaveGuard.exe $(DIST)/EnclaveGuard-$(VERSION)-windows-amd64.exe
	@echo "  ✓ $(DIST)/EnclaveGuard-$(VERSION)-windows-amd64.exe"
```

And add `enclaveguard` to the `.PHONY` line at the top:

```makefile
.PHONY: all build dist package sign-license enclaveguard clean
```

- [ ] **Step 2:** Add the equivalent to `build.ps1` — a new function plus a new `switch` case:

```powershell
function Build-EnclaveGuard {
    Ensure-Dir $Dist
    Write-Host "Building EnclaveGuard (Windows GUI)..."
    Push-Location cmd/enclaveguard/frontend
    npm install
    npm run build
    Pop-Location
    Push-Location cmd/enclaveguard
    wails build $LdFlags -o EnclaveGuard.exe -platform windows/amd64
    Pop-Location
    Copy-Item "cmd\enclaveguard\build\bin\EnclaveGuard.exe" "$Dist\EnclaveGuard-$Version-windows-amd64.exe"
    Write-Host "  + $Dist\EnclaveGuard-$Version-windows-amd64.exe"
}
```

Add `"enclaveguard" { Build-EnclaveGuard }` as a new case in the `switch ($Target)` block, and update the `default` error message to list it:

```powershell
    "enclaveguard" { Build-EnclaveGuard }
    default   { Write-Error "Unknown target '$Target'. Use: dist | package | sign | enclaveguard | clean | all" }
```

- [ ] **Step 3:** Run it end to end:

```powershell
.\build.ps1 -Target enclaveguard
Get-ChildItem dist\EnclaveGuard*
```

Expected: `dist\EnclaveGuard-<version>-windows-amd64.exe` is produced.

- [ ] **Step 4: Commit**

```bash
git add Makefile build.ps1
git commit -m "build: add enclaveguard build target"
```

### Task 33: Manual QA checklist

The tray/window/autostart/single-instance/notification pieces are native-Windows integration points that aren't meaningfully unit-testable (per spec §Testing). This task documents the checklist to run once EnclaveGuard is built, rather than adding more code.

**Files:**
- Create: `docs/superpowers/plans/2026-07-29-enclaveguard-manual-qa.md`

- [ ] **Step 1:** Write the checklist:

```markdown
# EnclaveGuard Manual QA Checklist

Run through this once after Phase 6 is complete and before calling v1 done.
Check each item and note pass/fail.

## Tray & popup window
- [ ] Tray icon appears in the system tray using the Enclave mark, with tooltip "EnclaveGuard".
- [ ] Left-clicking the tray icon shows the popup window flush above the taskbar (taskbar docked bottom — the default).
- [ ] Window has no title bar, no border, rounded corners, and does NOT appear in the taskbar or Alt-Tab list.
- [ ] Clicking anywhere outside the popup hides it within ~150ms.
- [ ] Dock the Windows taskbar to the left, top, and right (Settings → Personalization → Taskbar, or drag) and re-test popup anchoring for each — it should stay flush against the taskbar edge and fully on-screen.
- [ ] With two monitors connected, click the tray icon while the cursor is on the secondary monitor — popup appears on that monitor, correctly anchored.
- [ ] Move the cursor to the far right of the screen before clicking the tray icon — popup does not render off-screen (clamping works).

## Launch on startup
- [ ] Enable "Launch on Windows login" in Utilities, restart Windows (or sign out/in), confirm EnclaveGuard starts automatically and stays hidden in the tray (no popup on launch).
- [ ] Disable it, restart again, confirm it does NOT auto-launch.

## Single instance
- [ ] With EnclaveGuard already running, launch `EnclaveGuard.exe` a second time — the second process should exit immediately and the first instance's popup should appear (as if you'd clicked its tray icon).

## Crash containment
- [ ] Temporarily add a `panic("qa test")` inside `Hub.run()`'s `case c := <-h.register:` branch, rebuild, connect a test device to trigger it, and confirm: a toast notification fires, the relay comes back up, and the Default view's status returns to Online within a couple seconds. Remove the panic afterward.
- [ ] Repeat the panic 6 times within 5 minutes (or lower `crashRestartLimit` temporarily for the test) and confirm the Default view shows the persistent "crashed repeatedly" error banner instead of continuing to restart.

## Notifications
- [ ] Connect and disconnect a test device — confirm toast notifications fire for both.
- [ ] With an air-gapped `.zlic` license expiring within 7 days (sign a short-lived test license with `cmd/sign-license`), confirm the "license expiring soon" toast fires once.

## Debug bundle
- [ ] Click "Export debug bundle", save it, open the resulting zip, and confirm `config.json` has `OrgKey`/`AdminKey` masked (not the real values), `status.json` is present, and `log.txt` has recent log lines.

## Settings / .env import
- [ ] Edit every field in Settings, Save, click "Restart to apply", and confirm the relay comes back up with the new values (check `Status` in Default view — host/mode/port reflect the change).
- [ ] Point "Import .env…" at a real `.env` file from an existing headless deployment and confirm every field populates correctly, then Save and Restart.

## Self-update
- [ ] With a test release published under the `enclaveguard-windows-amd64` platform key (higher version than the running build), click "Check for updates" and confirm it downloads, verifies, swaps the binary, and restarts — and that it does NOT try to fetch the `windows-amd64` (headless) artifact instead.
```

- [ ] **Step 2: Commit**

```bash
git add docs/superpowers/plans/2026-07-29-enclaveguard-manual-qa.md
git commit -m "docs: add EnclaveGuard manual QA checklist"
```

---

## Self-Review Notes (for whoever executes this plan)

- **Spec coverage:** every spec section maps to at least one task — Architecture → Tasks 1–10; Process lifecycle → Tasks 6–9; Config & settings storage → Tasks 12–13; Window & tray behavior → Tasks 19–20, 23–24; UI structure → Tasks 27–31; Utility features table → Tasks 14–18, 21–24, 28, 31; Error handling → woven into Manager (port-bind errors in Task 6, license errors in Task 6, update failures in Task 9, crash loop in Task 7) and surfaced in the UI (Tasks 27, 28); Testing → every task with new logic has a paired `_test.go`, native-only pieces are called out explicitly and covered by Task 33 instead.
- **No placeholders:** every step has complete, real code — the only two intentional "coming later" stubs (Task 6's temporary `runSupervised`/`watchConnections`/`watchLicenseExpiry` bodies, and Task 27's placeholder `AdvancedView.tsx`) are explicitly replaced by name in a later, already-numbered task, not left open-ended.
- **Type consistency check:** `node.Config`, `node.StatusSnapshot`, `node.ConnectionInfo`, `node.UpdateCheckResult` field names/JSON tags are defined once (Tasks 1, 6, 9) and used identically everywhere downstream — `internal/settings`, `internal/debugbundle`, `cmd/enclaveguard/app.go`, and the TypeScript `lib/bindings.ts` types all match those exact shapes.
