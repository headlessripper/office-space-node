<div align="center">

<img src="enclave-node-space/public/brand/enclave-256.png" width="104" alt="Zashiron" />

# Office Space Node

### Your own private relay for SwiftDrop, self-hosted and under your control.

Run it on a machine you control, and your devices route their **transfers, chat, and clipboard sync** through your own infrastructure instead of the Zashiron cloud relay. Traffic stays inside your network.

<br/>

<img src="https://img.shields.io/badge/version-1.0.4-ff6b1a?style=flat-square" alt="version" />
<img src="https://img.shields.io/badge/platforms-Windows%20%C2%B7%20macOS%20%C2%B7%20Linux-070d1a?style=flat-square" alt="platforms" />
<img src="https://img.shields.io/badge/plan-Business%2B-2563eb?style=flat-square" alt="plan" />
<img src="https://img.shields.io/badge/built%20with-Go-00ADD8?style=flat-square&logo=go&logoColor=white" alt="go" />

<br/><br/>

<a href="https://huggingface.co/Zashiron/Zashiron_Storage/resolve/main/EnclaveNodeSpace-Setup-1.0.4.exe?download=true"><img src="https://img.shields.io/badge/Download_for_Windows-Enclave_Node_Space-ff6b1a?style=for-the-badge&logo=windows&logoColor=white" alt="Download Enclave Node Space" height="42" /></a>
&nbsp;
<a href="https://github.com/Zashiron/office-space-node/releases"><img src="https://img.shields.io/badge/Server_binaries-Releases-070d1a?style=for-the-badge&logo=github&logoColor=white" alt="Releases" height="42" /></a>

<br/><br/>

**[How it works](#how-it-works)** &nbsp;·&nbsp; **[Enclave Node Space](#enclave-node-space)** &nbsp;·&nbsp; **[Install](#download--install-headless--server)** &nbsp;·&nbsp; **[Configuration](#configuration-reference)** &nbsp;·&nbsp; **[Control API](#control--monitoring-api)** &nbsp;·&nbsp; **[Troubleshooting](#troubleshooting)**

</div>

<br/>

> **Plan requirement:** Office Space nodes require a **Business**, **Enterprise**, or **Enterprise Plus** plan. The node validates this against your organisation key on startup.

---

## Two ways to run

Pick the one that fits you. Both run the same relay engine.

<table>
<tr>
<th width="50%">🖥️ Enclave Node Space <sub>(desktop app)</sub></th>
<th width="50%">⌨️ Office Space Node <sub>(headless binary)</sub></th>
</tr>
<tr>
<td valign="top">

A polished **Windows desktop app** that bundles the relay and runs it for you. Click **Start** and you are live. No terminal, no config files.

- One-click start / stop / restart
- Live dashboard: devices, CPU, memory, uptime, logs
- Visual **workflow builder** to connect other services
- Optional **launch on login**
- Bundles and manages the node for you

**Best for:** everyday users and single machines.

<a href="https://huggingface.co/Zashiron/Zashiron_Storage/resolve/main/EnclaveNodeSpace-Setup-1.0.4.exe?download=true"><img src="https://img.shields.io/badge/Download_.exe-1.0.4-ff6b1a?style=for-the-badge&logo=windows&logoColor=white" alt="Download" /></a>

</td>
<td valign="top">

The self-contained **relay binary** for servers. Configure with a `.env` file or flags, run it, and manage it as a background service.

- Windows, macOS, Linux (amd64 / arm64)
- Runs as a systemd / launchd / Windows service
- Full HTTP control + monitoring API
- Air-gapped / on-premise mode
- Branch mode for multi-site deployments

**Best for:** servers, ops teams, always-on infrastructure.

<a href="https://github.com/Zashiron/office-space-node/releases"><img src="https://img.shields.io/badge/Get_the_binaries-Releases-070d1a?style=for-the-badge&logo=github&logoColor=white" alt="Releases" /></a>

</td>
</tr>
</table>

> The rest of this document covers the **headless / server** binary. For the desktop app, jump to [Enclave Node Space](#enclave-node-space).

---

## What's new in v1.0.4

- **ETPv2 transfer protocol.** The relay now speaks **ETPv2** exclusively, the same session protocol the SwiftDrop client uses. Transfers open a session, then stream file blocks in parallel over dedicated `role=data` connections with round-robin delivery and resumable, backpressure-tolerant sending. See [Transfer protocol (ETPv2)](#transfer-protocol-etpv2).
- **Full control & monitoring API** on the management port: live metrics (CPU / memory / device history), a streaming log feed, config read/write, remote restart, and a complete workflow/services API. See [Control & monitoring API](#control--monitoring-api).
- **Workflow orchestration** built into the node, connect external services and automate on top of the relay (manual, device-event, schedule, and webhook triggers).
- **UI-editable config** via `config.json` (`--config-file`), so the desktop app and dashboards can change settings that apply on the next restart.
- **`--disable-update`** to hand version management to an external manager (this is how Enclave Node Space ships its own bundled node).
- **Enclave Node Space**, a Windows desktop app that packages and drives the node.

---

## How it works

```
        +-------------+         register / heartbeat / telemetry (HTTPS)
        |  Your Node  | --------------------------------------> zashiron.org
        |  :47825 ws  |                                         (license check)
        |  :47826 mgmt|
        +------+------+
               |  WebSocket (ETPv2 transfers, chat, clipboard)
     +---------+---------+
     v         v         v
  Phone     Laptop    Desktop       <- your SwiftDrop devices
```

- **Port 47825**, the WebSocket relay your devices connect to. Must be reachable by them.
- **Port 47826**, a local management + control API (status, metrics, logs, connections, config, workflows). **Keep this private**, firewall it to your admin machines only.
- Devices speak **ETPv2** over the relay for file transfers (see [Transfer protocol](#transfer-protocol-etpv2)); chat and clipboard sync ride the same WebSocket connection.
- The node phones home to `zashiron.org` only for **license validation** (register on start, heartbeat every 6 h, telemetry every 60 s). No file content ever leaves your network through Zashiron in node mode. In **air-gapped mode** it never contacts Zashiron at all.

---

## Transfer protocol (ETPv2)

Office Space Node speaks **ETPv2**, the transfer protocol used by the SwiftDrop client. It is the only protocol this relay speaks. You do not configure anything for it; devices negotiate it automatically once they are pointed at your node.

How a transfer flows through the relay:

1. **Session setup.** The sender opens a transfer with a `transfer_session_request` carrying a manifest of the files. The receiver replies with `transfer_session_response`, and the node records which device receives the session's blocks.
2. **Parallel block streaming.** File blocks stream as binary frames prefixed with the session id. Devices open one or more dedicated `role=data` connections alongside their main control connection, and the node fans blocks out across them **round-robin** for throughput.
3. **Backpressure tolerance.** A data connection that is momentarily full is retried once in the background instead of being dropped, so large transfers do not die on a brief stall.
4. **Resume.** A receiver can advertise the blocks it still needs, and the sender resends only those.
5. **Completion.** `transfer_session_complete` closes the session and frees its routing state.

The relay never inspects or stores file contents; it only routes frames by session id. Transfer counts, bytes moved, and per-file metadata (name and size, read from the manifest) are surfaced in the [Enclave Node Space](#enclave-node-space) Analytics view and the node's `/api/analytics` endpoint.

---

## Enclave Node Space

<img src="enclave-node-space/public/brand/enclave-256.png" width="72" align="left" alt="Enclave" />

**The app for everyone.** Enclave Node Space is the friendly Interface for Office Space Node. it is a native Windows desktop app that bundles the relay, so a non-technical user can run and manage a node without ever touching a terminal.

<br clear="left"/>

**What you get**

- **One-click control**, start, stop, and restart the relay from the app. It manages the bundled `office-space-node.exe` for you.
- **Live dashboard**, real-time connected devices, CPU/memory charts, uptime, and node identity.
- **Connections**, see every connected device and disconnect any of them.
- **Workflow builder**, register external services (Slack, a CRM, an internal API, anything HTTP) and build automations that run on device events, a schedule, an inbound webhook, or on demand.
- **Live logs**, the node's log stream, right in the window, with export.
- **Settings**, every configuration field, saved and applied on the next restart.
- **Launch on login**, opt in during setup, or toggle it anytime.

Config and workflow data live in `%APPDATA%\Enclave Node Space`, so everything persists across sessions. The bundled node runs with self-update disabled, the app owns its version.

<div align="center">
<br/>
<a href="https://huggingface.co/Zashiron/Zashiron_Storage/resolve/main/EnclaveNodeSpace-Setup-1.0.4.exe?download=true"><img src="https://img.shields.io/badge/Download%20Enclave%20Node%20Space-Windows%20Installer%20%C2%B7%201.0.4-ff6b1a?style=for-the-badge&logo=windows&logoColor=white" alt="Download Enclave Node Space" height="46" /></a>
<br/><br/>
<sub>Direct download from source · <code>EnclaveNodeSpace-Setup-1.0.4.exe</code></sub>
</div>

> **Servers should still use the headless binary below.** Enclave Node Space manages a node on its own machine; for always-on infrastructure, run Office Space Node as a service.

---

## Download & install (headless / server)

1. Go to the [**Releases**](https://github.com/Zashiron/office-space-node/releases) page.
2. Download the archive for your platform:

   | Platform | File |
   |----------|------|
   | Windows (64-bit) | `office-space-node-vX.Y.Z-windows-amd64.zip` |
   | Windows (ARM64) | `office-space-node-vX.Y.Z-windows-arm64.zip` |
   | Linux (Intel/AMD) | `office-space-node-vX.Y.Z-linux-amd64.tar.gz` |
   | Linux (ARM, e.g. Raspberry Pi) | `office-space-node-vX.Y.Z-linux-arm64.tar.gz` |
   | macOS (Apple Silicon) | `office-space-node-vX.Y.Z-darwin-arm64.tar.gz` |
   | macOS (Intel) | `office-space-node-vX.Y.Z-darwin-amd64.tar.gz` |

3. Verify the download (optional but recommended) against `SHA256SUMS.txt` from the release:
   ```bash
   # Linux / macOS
   shasum -a 256 -c SHA256SUMS.txt --ignore-missing
   ```
   ```powershell
   # Windows
   (Get-FileHash .\office-space-node-vX.Y.Z-windows-amd64.zip -Algorithm SHA256).Hash
   ```

4. Extract it. Each archive contains:
   ```
   office-space-node(.exe)   the binary
   .env.example              copy to .env and fill in
   zlic_public.pem           license public key (air-gapped mode)
   run.sh / run.ps1          one-command launcher that loads .env
   install-service.sh/.ps1   optional: install as a background service
   README.md                 this file
   ```

There is no installer to run, the binary is self-contained.

---

## Quick start (online mode)

The fastest path: extract, configure, run.

### Windows

```powershell
# 1. Copy the template and edit it
Copy-Item .env.example .env
notepad .env          # set OFFICE_SPACE_ORG_KEY and OFFICE_SPACE_ADMIN_KEY

# 2. Launch (run.ps1 loads .env for you)
.\run.ps1
```

### Linux / macOS

```bash
# 1. Copy the template and edit it
cp .env.example .env
nano .env             # set OFFICE_SPACE_ORG_KEY and OFFICE_SPACE_ADMIN_KEY

# 2. Make it executable and launch (run.sh loads .env for you)
chmod +x office-space-node run.sh
./run.sh
```

You should see:
```
[node] starting  mode=primary  nodeId=...  port=47825  mgmt=47826
[license] org="Your Org"  plan=business  mode=online
[node] primary hub ready
[node] WebSocket server listening on :47825
[heartbeat] ok  plan=business
```

If you see a license error instead, jump to [Troubleshooting](#troubleshooting).

> **Where do I get my org key?** Zashiron dashboard -> **Settings -> API Key**. It's the same key your devices use to activate the app.

---

## Exposing the node to the internet

By default the node is only reachable on your **local network**. To use it from phones on mobile data, or laptops at another location, the WebSocket port (47825) must be reachable from the internet. Pick **one** of the methods below.

> **Before exposing anything:** set a strong `OFFICE_SPACE_ADMIN_KEY` (see [Security checklist](#security-checklist)). Prefer a method that gives you **TLS (`wss://`)**, Methods A and C do; raw port-forwarding (D) does not.

### Method A: Cloudflare Tunnel (recommended)

Free, automatic HTTPS/`wss://`, no port-forwarding, works behind CGNAT or a dynamic IP. Requires a domain managed in Cloudflare (a free Cloudflare account + any cheap domain works).

```bash
# 1. Install cloudflared
#    Windows:  winget install --id Cloudflare.cloudflared
#    macOS:    brew install cloudflared
#    Linux:    see https://pkg.cloudflare.com

# 2. Authenticate and create a named tunnel
cloudflared tunnel login
cloudflared tunnel create swiftdrop-node

# 3. Route a hostname to the tunnel
cloudflared tunnel route dns swiftdrop-node node.yourdomain.com

# 4. Run the tunnel pointing at your local node
cloudflared tunnel --url http://localhost:47825 run swiftdrop-node
```

Your node is now at **`wss://node.yourdomain.com/ws`**. Start the node with a matching host:

```bash
./office-space-node --host node.yourdomain.com
```

To keep the tunnel always-on, install it as a service: `cloudflared service install` (see Cloudflare docs).

**Instant test (no domain):**
```bash
cloudflared tunnel --url http://localhost:47825
```
This prints a temporary `https://<random>.trycloudflare.com` URL. Use `wss://<random>.trycloudflare.com/ws` in the app. Good for a quick trial; the URL changes each run.

### Method B: Tailscale (most private)

A WireGuard mesh VPN. Your devices and the node join the same private network; nothing is exposed publicly. Best when all devices are yours.

```bash
# Install Tailscale on the node machine AND on each device, sign into the same tailnet.
tailscale up
tailscale ip -4          # -> e.g. 100.101.102.103
```

Run the node normally, then point the app at `ws://100.101.102.103:47825/ws`. No firewall changes, no public exposure. (Devices need the Tailscale app installed and connected.)

### Method C: VPS reverse proxy (full control)

Run the node on a cloud VM (or any box with a public IP) behind nginx with a Let's Encrypt certificate.

```nginx
# /etc/nginx/sites-available/swiftdrop-node
server {
    listen 443 ssl;
    server_name node.yourdomain.com;

    ssl_certificate     /etc/letsencrypt/live/node.yourdomain.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/node.yourdomain.com/privkey.pem;

    location /ws {
        proxy_pass         http://127.0.0.1:47825;
        proxy_http_version 1.1;
        proxy_set_header   Upgrade    $http_upgrade;   # WebSocket upgrade
        proxy_set_header   Connection "upgrade";
        proxy_set_header   Host       $host;
        proxy_read_timeout 3600s;                      # long-lived transfers
    }
}
```

```bash
sudo certbot --nginx -d node.yourdomain.com
sudo systemctl reload nginx
```

App URL: `wss://node.yourdomain.com/ws`. Run the node bound to localhost only (`--host node.yourdomain.com`, the relay still listens on `:47825` for nginx).

### Method D: Router port-forward (simplest, least secure)

Forward an external port on your router to the node machine. **No TLS** (`ws://`), needs a static IP or dynamic DNS, and exposes the port directly. Fine for a quick LAN-to-WAN test, not recommended for production.

1. Give the node machine a static LAN IP (e.g. `192.168.1.168`).
2. On your router, forward external `47825/TCP` -> `192.168.1.168:47825`.
3. Find your public IP (`curl ifconfig.me`) or set up dynamic DNS (No-IP, DuckDNS).
4. App URL: `ws://<public-ip-or-ddns>:47825/ws`.

| Method | TLS | Public IP needed | Behind CGNAT | Effort |
|--------|-----|------------------|--------------|--------|
| A, Cloudflare Tunnel | yes `wss://` | no | works | Low |
| B, Tailscale | yes (VPN) | no | works | Low |
| C, VPS + nginx | yes `wss://` | yes (the VPS) | n/a | Medium |
| D, Port-forward | no `ws://` | yes | fails | Low |

---

## Pointing the app at your node

On each SwiftDrop device:

1. Open **Settings -> Office Space Node**.
2. Toggle **Use Custom Node** on.
3. Enter the node's WebSocket URL:
   - Internet (Cloudflare/VPS): `wss://node.yourdomain.com/ws`
   - LAN / Tailscale: `ws://<ip>:47825/ws`
4. Save. The device reconnects through your node (Air Mode now routes via the node).

> Requires a Business plan or higher on the device's organisation, the same plan that lets you run the node.

---

## Configuration reference

Every setting can be passed as a **CLI flag** or an **environment variable**. Flags win over env vars; env vars win over defaults. If a `config.json` is present (see `--config-file`), its non-empty values are applied on top.

| Flag | Env var | Default | Description |
|------|---------|---------|-------------|
| `--org-key` | `OFFICE_SPACE_ORG_KEY` | none | Organisation API key (required in online mode) |
| `--mode` | `OFFICE_SPACE_MODE` | `primary` | `primary` or `branch` |
| `--host` | `OFFICE_SPACE_HOST` | none | Public hostname/IP advertised to Zashiron & devices |
| `--port` | `OFFICE_SPACE_PORT` | `47825` | WebSocket relay port |
| `--mgmt-port` | `OFFICE_SPACE_MGMT_PORT` | `47826` | Management + control API port (keep private) |
| `--admin-key` | `OFFICE_SPACE_ADMIN_KEY` | none | Secret for mutating API calls (`X-Admin-Key`) |
| `--primary-url` | `OFFICE_SPACE_PRIMARY_URL` | none | Primary node WS URL (branch mode only) |
| `--license-file` | `OFFICE_SPACE_LICENSE_FILE` | none | Path to `.zlic` file (enables air-gapped mode) |
| `--node-id-file` | `OFFICE_SPACE_NODE_ID_FILE` | `node-id` | File that persists the node UUID |
| `--config-file` | `OFFICE_SPACE_CONFIG_FILE` | `config.json` | UI-editable config; values apply on next restart |
| `--disable-update` | `OFFICE_SPACE_DISABLE_UPDATE` | `false` | Turn off self-update (managed externally) |
| `--api-url` | `OFFICE_SPACE_API_URL` | `https://zashiron.org` | Zashiron API base URL |
| `--version` | none |, | Print version and exit |

> **Valid port range is 1-65535.** Values like `80840` are invalid and the OS will reject them. Common choices: `47825` (default), `8080`, `443` (behind a proxy).

### config.json

The node reads an optional JSON file (default `config.json` next to the binary, or wherever `--config-file` points). Enclave Node Space and dashboards write to it so settings can be edited without hand-editing `.env`. Any field left empty is ignored so it never clobbers an env/flag value. Changes take effect on the **next restart**.

```json
{
  "orgKey": "",
  "adminKey": "",
  "mode": "primary",
  "host": "node.example.com",
  "port": 47825,
  "mgmtPort": 47826,
  "primaryUrl": "",
  "licenseFile": "",
  "nodeIdFile": "node-id",
  "apiUrl": "https://zashiron.org"
}
```

---

## Air-gapped / on-premise mode

For networks with **no outbound internet**, use a signed `.zlic` license file instead of an org key. The node never contacts Zashiron; validity is enforced by the expiry date embedded in the signed file.

1. Obtain your `.zlic` file from Zashiron (Enterprise).
2. Copy it and `zlic_public.pem` to the server.
3. Run:
   ```bash
   ./office-space-node \
     --license-file /etc/office-space/license.zlic \
     --host node.lan \
     --admin-key "$(openssl rand -hex 32)"
   ```

The `zlic_public.pem` shipped in the archive is the key the node uses to verify the signature, keep it next to the binary.

---

## Running as a background service

The archives include `install-service` helpers. You can also set it up manually.

### Linux: systemd

```ini
# /etc/systemd/system/office-space-node.service
[Unit]
Description=Office Space Node (SwiftDrop relay)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=/opt/office-space-node
EnvironmentFile=/opt/office-space-node/.env
ExecStart=/opt/office-space-node/office-space-node
Restart=always
RestartSec=5
# Hardening
DynamicUser=yes
NoNewPrivileges=yes
ProtectSystem=strict
ReadWritePaths=/opt/office-space-node

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable --now office-space-node
sudo journalctl -fu office-space-node      # live logs
```

### macOS: launchd

```xml
<!-- ~/Library/LaunchAgents/org.zashiron.office-space-node.plist -->
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"
  "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>            <string>org.zashiron.office-space-node</string>
  <key>ProgramArguments</key> <array><string>/usr/local/bin/office-space-node</string></array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>OFFICE_SPACE_ORG_KEY</key>   <string>YOUR_KEY</string>
    <key>OFFICE_SPACE_HOST</key>      <string>node.example.com</string>
    <key>OFFICE_SPACE_ADMIN_KEY</key> <string>YOUR_ADMIN_SECRET</string>
  </dict>
  <key>RunAtLoad</key> <true/>
  <key>KeepAlive</key> <true/>
</dict>
</plist>
```

```bash
launchctl load ~/Library/LaunchAgents/org.zashiron.office-space-node.plist
```

### Windows: service via NSSM

```powershell
choco install nssm
nssm install OfficeSpaceNode "C:\office-space-node\office-space-node.exe"
nssm set OfficeSpaceNode AppDirectory "C:\office-space-node"
nssm set OfficeSpaceNode AppEnvironmentExtra `
  "OFFICE_SPACE_ORG_KEY=..." `
  "OFFICE_SPACE_HOST=..." `
  "OFFICE_SPACE_ADMIN_KEY=..."
nssm start OfficeSpaceNode
```

Or use the bundled `install-service.ps1` (wraps the above), run from an elevated PowerShell.

> On a personal Windows machine, **[Enclave Node Space](#enclave-node-space)** is the easier route, it installs, runs, and (optionally) launches the node on login with no service setup.

---

## Branch mode (multi-site)

Run a **primary** node at HQ and **branch** nodes at remote offices. Branch nodes transparently proxy every device connection to the primary, so the primary handles all routing and no app changes are needed.

```bash
# Primary (HQ), must be reachable by the branches
./office-space-node --mode primary --host hq.example.com --org-key <key>

# Branch (remote office)
./office-space-node --mode branch \
  --primary-url wss://hq.example.com/ws \
  --host branch1.example.com \
  --org-key <key>
```

Devices at a branch connect to their local branch node; traffic flows branch -> primary -> destination.

---

## Control & monitoring API

The management server (port **47826**, keep it private) serves a full control surface under `/api/*`. **Read** endpoints are open on the private port; **mutating** endpoints require the `X-Admin-Key` header when an admin key is set. All responses are JSON, and the API sends permissive CORS headers so local dashboards (like Enclave Node Space) can call it.

### Observability

| Method & path | Description |
|---------------|-------------|
| `GET /api/health` | Liveness probe: `{ ok, nodeId, mode }` |
| `GET /api/status` | Node id, mode, version, host, ports, uptime, device count, org/plan, live CPU & memory |
| `GET /api/metrics` | Latest sample + a rolling history of CPU %, memory, device count, goroutines |
| `GET /api/connections` | Connected devices (id, platform, name, connected-at) |
| `GET /api/logs?limit=N` | Recent log lines from the in-memory ring buffer |
| `GET /api/logs/stream` | Server-Sent Events stream of live log lines |

### Control (require `X-Admin-Key`)

| Method & path | Description |
|---------------|-------------|
| `POST /api/connections/{id}/kick` | Force-disconnect a device |
| `GET /api/config` · `PUT /api/config` | Read / write the node configuration (persists to `config.json`) |
| `POST /api/control/restart` | Restart the node to apply configuration changes |

### Workflow orchestration

| Method & path | Description |
|---------------|-------------|
| `GET/POST /api/services` · `GET/PUT/DELETE /api/services/{id}` | Manage external services (any HTTP/REST endpoint) |
| `GET/POST /api/workflows` · `GET/PUT/DELETE /api/workflows/{id}` | Manage workflows (a trigger + action nodes) |
| `POST /api/workflows/{id}/run` | Run a workflow now |
| `GET /api/runs?workflowId=&limit=` | Execution history with per-step request/response |
| `POST /api/hooks/{path}` | Inbound webhook that triggers matching workflows |

Workflows can be triggered **manually**, on **device events** (`device.connected` / `device.disconnected`), on a **schedule**, or by an inbound **webhook**. Action nodes call a service over HTTP, with `{{trigger.data.x}}` templating from the trigger payload and upstream steps.

```bash
# Live status and metrics
curl http://localhost:47826/api/status
curl http://localhost:47826/api/metrics

# Kick a device (admin key required)
curl -X POST -H "X-Admin-Key: $OFFICE_SPACE_ADMIN_KEY" \
  http://localhost:47826/api/connections/<device-uuid>/kick
```

> **Legacy endpoints** `GET /health`, `GET /status`, `GET /connections`, and `POST /admin/kick/:deviceId` (on both the relay and management ports) remain available for existing tooling and the Zashiron dashboard's remote kick.

---

## Auto-update

In online mode the node checks for a newer release on every heartbeat (every 6 h). If the Zashiron API advertises a newer version for your platform, the node downloads it, verifies its SHA-256, atomically replaces itself, and restarts, no manual intervention. Check the running version any time with:

```bash
./office-space-node --version
```

Pass **`--disable-update`** (or `OFFICE_SPACE_DISABLE_UPDATE=1`) to turn this off when an external manager owns the binary's version, this is how **Enclave Node Space** ships and pins its bundled node. Air-gapped nodes never auto-update; replace the binary manually.

---

## Security checklist

- [ ] **Set `OFFICE_SPACE_ADMIN_KEY`** to a strong random value (`openssl rand -hex 32`). Without it, the kick and control endpoints are unauthenticated.
- [ ] **Firewall port 47826** (management + control API) to your admin machines only, never expose it publicly.
- [ ] **Use TLS** for internet exposure (Cloudflare Tunnel or nginx + Let's Encrypt -> `wss://`). Avoid plain `ws://` over the internet.
- [ ] **Keep `.env` and `config.json` private**, they hold your org key and admin key. Both are git-ignored by default; never commit them.
- [ ] **Run as a non-root/limited user** (the systemd unit uses `DynamicUser=yes`).
- [ ] **Restrict port 47825** with the firewall to the networks/tunnels that actually need it.

---

## Troubleshooting

**`license error: registration failed (HTTP 500)`**
A server-side error during registration. The message now includes the underlying cause. Most common: a Zashiron-side database misconfiguration, contact support@zashiron.org with the full error line.

**`registration denied (plan too low)`**
Your organisation isn't on Business or higher. Upgrade at zashiron.org/pricing.

**`license error: ... HTTP 401`**
The org key is wrong or empty. Copy it again from the dashboard (Settings -> API Key).

**`telemetry push failed: context deadline exceeded`**
Harmless, telemetry is best-effort stats and retries on the next 60 s tick. Only a problem if it happens *every* cycle (check the node's outbound internet).

**Devices can't connect / "site can't be reached"**
- Confirm the node shows `WebSocket server listening on :47825`.
- From a device, test reachability: `curl http://<host>:47825/ws` should return an HTTP 400 (it's a WS endpoint), that means it's reachable. A timeout means a firewall/exposure problem; revisit [Exposing the node](#exposing-the-node-to-the-internet).
- Using `wss://`? The proxy/tunnel must forward the WebSocket `Upgrade` header (see Method C nginx config).

**Port binding fails**
Another process is using 47825/47826, or you passed an out-of-range port. Pick a free port in 1-65535.

**Node exits after `subscription lapsed`**
The plan was downgraded/cancelled. The node shuts down gracefully once the API reports the subscription is no longer valid.

**Enclave Node Space: "node exited" right after Start**
Open the **Logs** view, the node's own output explains why (most often a missing or wrong org key). Set it in **Settings**, then **Save & Restart**.

---

## Building from source

Requires Go 1.21+.

```bash
git clone https://github.com/Zashiron/office-space-node
cd office-space-node

# Current platform
go build -o office-space-node .

# All platforms + release archives (PowerShell)
.\build.ps1

# All platforms + release archives (make / Git Bash)
make all
```

Release archives land in `dist/archives/`. The build injects the version from the
git tag via `-ldflags "-X main.Version=<tag>"`, so tag before releasing:

```bash
git tag v1.1.0 && git push --tags
.\build.ps1            # produces office-space-node-v1.1.0-*.{zip,tar.gz}
```

Building the **Enclave Node Space** desktop app lives in [`enclave-node-space/`](enclave-node-space/), see its [README](enclave-node-space/README.md).

---

## Support

- **Dashboard:** https://zashiron.org/dashboard/nodes
- **Email:** support@zashiron.org
- **Status:** https://zashiron.org/status

<div align="center">
<br/>
<sub>© Zashiron Ltd · SwiftDrop Office Space Node · Enclave Node Space</sub>
</div>
