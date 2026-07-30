# Enclave Node Space

An advanced web control surface for the [Office Space Node](../README.md) relay.
It turns the headless Go binary into a live, visual command center - monitor
connected devices, kick sessions, tune every configuration field, visualise the
relay pipeline, and watch the node's lifecycle - all in the Enclave brand
identity (navy `#070d1a` · light `#f2f4f8` · orange `#ff6b1a`).

> Enclave Node Space is a companion **over** the Office Space Node, not a fork of
> it. The node keeps running exactly as before; this UI talks to its existing
> management (`:47826`) and admin (`:47825`) HTTP endpoints.

## Stack

- **React 18 + TypeScript + Vite**
- **Tailwind CSS** with a shadcn/ui token system (`components/ui`)
- **shadcn/ui** primitives (button, card, badge, input, label, switch, tabs,
  tooltip, dialog, separator, sonner)
- **Framer Motion** for page/stat/list animation
- **Three.js** dotted-surface backdrop + a WebGL shader hero
- **next-themes** for dark/light theming

## Getting started

```bash
cd enclave-node-space
npm install
npm run dev
```

Open http://localhost:5990.

Everything is driven by **live data from your running node** - there is no mock
mode. If the node is unreachable the console shows an offline banner rather than
fabricated numbers.

### Pointing at your node

The Vite dev server proxies the node's control API. The Office Space Node serves
its entire `/api/*` surface on the management port (default `:47826`):

| Proxy path | Target                | Examples                                              |
| ---------- | --------------------- | ---------------------------------------------------- |
| `/api`     | `:47826` (management) | `/api/status`, `/api/metrics`, `/api/logs/stream`, `/api/connections/:id/kick`, `/api/config`, `/api/control/restart`, `/api/services`, `/api/workflows`, `/api/runs` |

Override the target when your node runs elsewhere:

```bash
VITE_NODE_API_URL=http://10.0.0.5:47826 npm run dev
```

The **Admin key** (set in Settings, or auto-adopted from the node's own config on
a trusted port) is sent as `X-Admin-Key` on every mutating request and stored
only in your browser's `localStorage`.

## Views

| View        | What it does                                                                              |
| ----------- | ---------------------------------------------------------------------------------------- |
| Overview    | Live status, real CPU/memory/uptime/device charts, node identity, and a **Restart** control |
| Connections | Table of connected devices with per-row kick + confirmation                              |
| Workflow    | **Orchestration builder** - register services and build/run automations on top of the node |
| Lifecycle   | Orbital timeline whose stage states reflect the live running node                        |
| Logs        | Real log stream (SSE) with level filter + export                                         |
| Settings    | Every `Config` field, mode selector, `.env` export, **Save & Restart**                   |

## Workflow orchestration

The Workflow view is a real API/orchestration layer over the node:

- **Services** - register any HTTP/REST endpoint (Slack, a CRM, an internal
  microservice) with base URL, auth header, and default headers. Add, edit, and
  remove them freely.
- **Workflows** - build a graph of a trigger + action nodes. Each action calls a
  service; request bodies/paths support `{{trigger.data.x}}` templating from the
  trigger payload and upstream step outputs.
- **Triggers** - `manual` (Run button), `event` (`device.connected` /
  `device.disconnected` from the relay), `schedule` (every N seconds), or
  `webhook` (`POST /api/hooks/:path`).
- **Runs** - every execution is recorded with per-step HTTP status, request, and
  response, visible in the run history.

Services, workflows, and run history persist to `enclave-data/*.json` beside the
node binary.

## Build

```bash
npm run build      # tsc + vite build -> dist/
npm run preview
```

## Desktop app (Windows)

Enclave Node Space also ships as a native Windows desktop app that bundles the
`office-space-node.exe` relay and manages it as a child process. This is the
distribution for everyday users; servers keep running the headless node binary
directly.

What the desktop build adds over the web build:

- A frameless window with a custom Enclave title bar (minimize / maximize /
  close, drag region, live node-status pill).
- **Start / Stop / Restart the node** straight from the UI (Overview and
  Settings). No relay is running until you start it.
- Config and workflow data live in `%APPDATA%\Enclave Node Space` so they
  **persist permanently** across sessions. Settings can be edited even while the
  node is stopped, then applied on the next start.
- **Launch on Windows login** and **auto-start the node on app open** toggles
  (Settings -> Desktop & startup).

### Run it in development

```bash
npm install
npm run electron:dev   # starts Vite + Electron, loads the dev server
```

### Package + build the installer

```bash
# 1. copy the Windows relay binary the app will manage
cp ../dist/bin/office-space-node-windows-amd64.exe electron/resources/office-space-node.exe

# 2. build the frontend and package the Electron app (-> dist-desktop/win-unpacked)
npm run build
npx electron-builder --win dir

# 3. compile the installer with Inno Setup 6
"C:\Program Files (x86)\Inno Setup 6\ISCC.exe" installer\enclave-node-space.iss
# -> dist-desktop\EnclaveNodeSpace-Setup-1.0.0.exe
```

The installer is a per-user install (no admin prompt), creates Start Menu and
optional Desktop shortcuts, and offers a "launch on login" checkbox. The in-app
autostart toggle does the same thing at runtime, so either path works.

### How the desktop app talks to the node

In the browser the Vite proxy handles `/api`. In the packaged app the renderer
calls the node's management API directly at `http://127.0.0.1:<mgmtPort>/api`
(the node sends permissive CORS headers). The Electron main process spawns the
relay with `--config-file %APPDATA%\Enclave Node Space\config.json`, so the node
reads and writes the same config the UI edits, and its `enclave-data` workflow
store sits right beside it.

## Cross-platform node binaries

The relay itself is a single static Go binary with no cgo, cross-compiled for
every platform (see `../dist/bin`):

| Platform            | Binary                               |
| ------------------- | ------------------------------------ |
| Windows x64         | `office-space-node-windows-amd64.exe`|
| Windows ARM64       | `office-space-node-windows-arm64.exe`|
| Linux x64           | `office-space-node-linux-amd64`      |
| Linux ARM64         | `office-space-node-linux-arm64`      |
| macOS Intel         | `office-space-node-darwin-amd64`     |
| macOS Apple Silicon | `office-space-node-darwin-arm64`     |
