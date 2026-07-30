# EnclaveGuard: GUI variant of Office Space Node

- **Status:** Approved
- **Date:** 2026-07-29
- **Scope:** Windows only for v1 (macOS/Linux later, same codebase)

## Summary

Office Space Node ships today as a single headless Go binary (`office-space-node.exe`) run via `run.ps1`/`run.sh` or installed as a background service (NSSM on Windows). This spec adds a **second, GUI-driven distribution** of the same relay called **EnclaveGuard** - a Windows tray application (hidden main window, popup UI anchored above the tray icon, styled after the NetBird desktop client) branded with the Enclave identity (`C:\Users\nateg\Documents\Enclave-Icon-pack-3`: dark navy `#070d1a`, light background `#f2f4f8`, orange accent `#ff6b1a`, concentric-arc mark).

The headless binary is unchanged in behavior and remains the deployment path for servers. EnclaveGuard is the everyday way to run the node on a personal Windows machine - it runs the relay **in-process**, with the tray/window as a control surface over the same Go code the headless binary calls, not a separate implementation.

## Non-goals (v1)

- macOS/Linux builds of EnclaveGuard (architecture will support them later behind the same interfaces; not built now).
- Hot-reload of relay config without a restart (config changes apply via an explicit Restart action).
- Remote-control of a node running on a different machine (EnclaveGuard only manages a node in its own process).
- Encrypting `config.json` at rest (same plaintext-on-disk posture as today's `.env`, scoped to the per-user `%APPDATA%` directory).

## Architecture: package layout

All relay/license/update logic currently living in `package main` at the repo root moves into an importable package, shared by both binaries:

```
cmd/office-space-node/   → today's main.go, unchanged runtime behavior, imports internal/node
cmd/enclaveguard/        → new Wails v2 app, imports internal/node directly
internal/node/           → Config, Manager, Hub, BranchProxy, Relay interface, license.go,
                            heartbeat.go, telemetry.go, sysmetrics.go, update.go, management.go, branch.go
internal/autostart/      → Windows Run-key registration (interface shaped for macOS/Linux later)
internal/wintray/        → native Win32 helpers for tray-anchored popup behavior
frontend/                → React + Tailwind UI in Enclave brand colors
```

**Existing-code fix folded into this move:** `update.go`'s `extractBinary` hardcodes the expected binary name as `"office-space-node"` / `"office-space-node.exe"`. Change it to derive the name from `filepath.Base(os.Executable())` so the identical download/verify/swap routine works unmodified for both `office-space-node.exe` and `EnclaveGuard.exe`.

No other behavioral changes to existing relay/license/update logic - this is a mechanical move to a new package boundary, not a rewrite.

## Process lifecycle: `node.Manager`

Today's `main()` is a single linear function that blocks on an OS signal until shutdown. A GUI needs to start/stop/restart the relay repeatedly within one process lifetime, so `internal/node` gains:

```go
type Manager struct {
    // cfg, the two http.Servers (:port and :mgmt-port), the active Relay
    // (Hub or BranchProxy), heartbeat/telemetry cancel funcs, a mutex.
}

func NewManager() *Manager
func (m *Manager) Start(cfg Config) error
func (m *Manager) Stop() error
func (m *Manager) Restart(cfg Config) error
func (m *Manager) Status() StatusSnapshot
```

`cmd/office-space-node/main.go` becomes: build a `Manager`, call `Start`, block on `SIGTERM`/`SIGINT`, call `Stop`. `EnclaveGuard` calls the same `Start`/`Stop`/`Restart` from Wails-bound methods invoked by the UI - no HTTP round-trip needed since it's all in-process. The existing `:47825` (WebSocket) and `:47826` (management) HTTP servers still start exactly as before, so external tooling (the Zashiron dashboard's remote-kick, any monitoring) keeps working unchanged.

**Crash containment:** the hub's run loop is wrapped with `recover()`. A panic there is logged, fires a desktop notification, and auto-restarts just the relay component. If it fails 5 times within a 5-minute rolling window, auto-restart stops and a persistent error banner is shown in the UI with a manual "Retry" button - this avoids a silent infinite crash loop while still self-healing from transient failures.

## Config & settings storage

EnclaveGuard has its own settings file: `%APPDATA%\EnclaveGuard\config.json`, holding the same fields as the existing `Config` struct (org key, admin key, mode, host, port, mgmt port, primary URL, license file, node-id file, API URL).

**First run:** EnclaveGuard checks for a `.env` next to its own executable and offers a "browse for a .env file" option; either path parses the file into `Config` and writes `config.json`.

**Editing:** the Settings screen in the Advanced view writes to `config.json`. Changes take effect on the next Restart (an explicit UI action), not automatically - consistent with the current flag-parse-once model and with the user's confirmed acceptance of "restart to apply."

**At-rest posture:** plaintext JSON in the per-user `%APPDATA%` directory - the same posture as today's git-ignored `.env` file. Not a regression; encryption at rest is explicitly out of scope for v1.

## Window & tray behavior (Windows-specific, `internal/wintray`)

The core requirement driving this section: an exact match for NetBird's borderless popup anchored above the tray icon.

1. **Frameless, transparent, rounded, no taskbar entry.** The Wails window is created with `Frameless: true` and a transparent background. Immediately after creation, a syscall pass (via `golang.org/x/sys/windows`) sets `WS_EX_TOOLWINDOW` and clears `WS_EX_APPWINDOW` on the native HWND - this is what removes the window from the taskbar and Alt-Tab, matching NetBird/Tailscale/Slack-style tray popups. Rounded corners and drop shadow are rendered in CSS on the frontend's root container.
2. **Anchored above the tray icon.** On a tray-icon click (via `energye/systray`'s click handler - Wails v2 has no first-party tray API, this is the standard pairing), the handler:
   - Reads the current cursor position (accurate immediately after the click that triggered it).
   - Resolves the taskbar's screen edge via the monitor work-area API, so it's correct whether the taskbar is docked bottom, top, or a side, and on the correct monitor in multi-monitor setups.
   - Positions the window's bottom edge just above that edge, horizontally clamped so the window never renders off-screen.
   - Calls Wails' `WindowSetPosition` then `WindowShow`, and focuses it.
3. **Click-away to dismiss.** While the popup is visible, a lightweight foreground-window poll (~150ms interval) hides the window the instant OS focus moves to a different window - matching the video's dismiss-on-blur behavior. The poll only runs while the popup is shown, so it costs nothing at rest.
4. **Icon assets.** `1024x1024.ico` from the Enclave icon pack is already a multi-resolution ICO - used directly as both the tray icon and the Wails window/app icon; no new icon generation needed.

## UI: Default view / Advanced view

Structure mirrors the NetBird client (per the earlier `/watch` session on that video), restyled in Enclave brand colors (`#070d1a` / `#f2f4f8` / `#ff6b1a`, concentric-arc mark):

- **Default view** - relay running/stopped toggle, host + mode display, live connected-device count, current org/profile indicator.
- **Advanced view** - full connections table (per-row kick button, calling the in-process `Relay.Kick` directly - no HTTP loopback needed), every config field below, license/plan status, branch-mode (primary/branch + primary URL) setup, a live log-tailing pane, "Export debug bundle," "Check for updates," and the "Launch on startup" toggle.

All fields from `Config` are editable in v1:

| Flag | Env var | Editable in EnclaveGuard UI |
|---|---|---|
| `--org-key` | `OFFICE_SPACE_ORG_KEY` | ✅ |
| `--admin-key` | `OFFICE_SPACE_ADMIN_KEY` | ✅ |
| `--mode` | `OFFICE_SPACE_MODE` | ✅ |
| `--host` | `OFFICE_SPACE_HOST` | ✅ |
| `--port` | `OFFICE_SPACE_PORT` | ✅ |
| `--mgmt-port` | `OFFICE_SPACE_MGMT_PORT` | ✅ |
| `--primary-url` | `OFFICE_SPACE_PRIMARY_URL` | ✅ |
| `--license-file` | `OFFICE_SPACE_LICENSE_FILE` | ✅ |
| `--node-id-file` | `OFFICE_SPACE_NODE_ID_FILE` | ✅ |
| `--api-url` | `OFFICE_SPACE_API_URL` | ✅ |

## Utility features → implementation mapping

| Feature | Implementation |
|---|---|
| Launch on Windows login, start hidden to tray | `internal/autostart` registers a per-user registry Run-key entry; Wails app starts with `StartHidden: true` |
| Single instance | A named mutex (e.g. `Global\EnclaveGuard`) is checked at startup; if already held, the new process signals the running instance to show its popup, then exits |
| Crash auto-restart | `recover()`-wrapped supervisor around the relay's run loop, capped at 5 restarts / 5 minutes (see Process lifecycle) |
| EnclaveGuard self-update | Reuses the fixed `update.go` routine (binary-name-agnostic after the `extractBinary` fix). Uses a distinct platform key (`enclaveguard-windows-amd64` vs. the headless binary's `windows-amd64`) so the releases API can serve each binary its own artifact from the same `/api/releases/latest` response |
| Desktop notifications | Windows toast notifications (`go-toast/toast`) on device connect/disconnect, license-expiring-soon, and crash-restart events |
| Debug bundle export | Zip of redacted `config.json` (org/admin key masked) + last ~2000 log lines (ring buffer) + a status snapshot, written via the native Save File dialog |
| Live log viewer | `log` output tee'd into the same ring buffer that feeds the debug bundle, polled/pushed into the Advanced view's log pane |
| `.env` import | First-run detection next to the executable, plus a manual "browse for .env" option, both parsing into `config.json` |

## Error handling

- **Port already in use on Start:** inline error banner in the UI pointing at the relevant Settings field (relay port or mgmt port).
- **License errors:** the same error text the CLI already produces (`resolveLicense`), shown in a dedicated banner rather than only going to a log.
- **Update failures:** logged and toasted, silently retried on the next cycle - consistent with the existing best-effort auto-update philosophy in `update.go`.
- **Crash loop:** after the 5-restarts/5-minutes cap is hit, auto-restart stops; a persistent error state with a manual "Retry" button is shown, and the debug-bundle export is surfaced as the next step.

## Testing

The repository currently has zero `_test.go` files. This spec adds:
- Unit tests (Go's standard `testing` package) for `node.Manager`'s `Start`/`Stop`/`Restart` lifecycle, including the crash-restart cap logic.
- Unit tests for `config.json` load/save and `.env` import parsing.
- The tray/window/autostart pieces are native-Windows integration points not meaningfully unit-testable; these get a manual QA checklist in the implementation plan (tray click → popup position correctness across single/multi-monitor and taskbar-position variants, click-away dismiss, autostart registry entry, single-instance behavior, crash-restart observed via a deliberately panicking test hook).

## Dependencies introduced

- [Wails v2](https://wails.io) (Go + native WebView2 frontend host)
- `github.com/energye/systray` (tray icon; Wails v2 has no first-party tray API)
- `golang.org/x/sys/windows` (native window-style syscalls for the tool-window/no-taskbar behavior)
- `github.com/go-toast/toast` (Windows desktop notifications)
- React + Tailwind CSS (frontend, matching the existing brand asset set)
