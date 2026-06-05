# Office Space Node

A self-hosted WebSocket relay for **SwiftDrop**. Run it on a machine you control and your devices route their transfers, chat, and clipboard sync through it instead of the Zashiron cloud relay — keeping traffic inside your own infrastructure.

> **Plan requirement:** Office Space nodes require a **Business**, **Enterprise**, or **Enterprise Plus** plan. The node validates this against your organisation key on startup.

---

## Table of contents

1. [How it works](#how-it-works)
2. [Download & install](#download--install)
3. [Quick start (online mode)](#quick-start-online-mode)
4. [Exposing the node to the internet](#exposing-the-node-to-the-internet) ← **most people need this**
5. [Pointing the app at your node](#pointing-the-app-at-your-node)
6. [Configuration reference](#configuration-reference)
7. [Air-gapped / on-premise mode](#air-gapped--on-premise-mode)
8. [Running as a background service](#running-as-a-background-service)
9. [Branch mode (multi-site)](#branch-mode-multi-site)
10. [Management & monitoring API](#management--monitoring-api)
11. [Auto-update](#auto-update)
12. [Security checklist](#security-checklist)
13. [Troubleshooting](#troubleshooting)
14. [Building from source](#building-from-source)
15. [Support](#support)

---

## How it works

```
        ┌─────────────┐         register / heartbeat / telemetry (HTTPS)
        │  Your Node  │ ───────────────────────────────────────► zashiron.org
        │  :47825 ws  │                                          (license check)
        │  :47826 mgmt│
        └──────┬──────┘
               │  WebSocket (file transfers, chat, clipboard)
     ┌─────────┼─────────┐
     ▼         ▼         ▼
  Phone     Laptop    Desktop      ← your SwiftDrop devices
```

- **Port 47825** — the WebSocket relay your devices connect to. Must be reachable by them.
- **Port 47826** — a local management API (health, status, connected devices, admin kick). **Keep this private** — firewall it to your admin machines only.
- The node phones home to `zashiron.org` only for **license validation** (register on start, heartbeat every 6 h, telemetry every 60 s). No file content ever leaves your network through Zashiron in node mode. In **air-gapped mode** it never contacts Zashiron at all.

---

## Download & install

1. Go to the [**Releases**](https://github.com/Zashiron/office-space-node/releases) page.
2. Download the archive for your platform:

   | Platform | File |
   |----------|------|
   | Windows (64-bit) | `office-space-node-vX.Y.Z-windows-amd64.zip` |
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

There is no installer to run — the binary is self-contained.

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
[heartbeat] ok — plan=business
```

If you see a license error instead, jump to [Troubleshooting](#troubleshooting).

> **Where do I get my org key?** Zashiron dashboard → **Settings → API Key**. It's the same key your devices use to activate the app.

---

## Exposing the node to the internet

By default the node is only reachable on your **local network**. To use it from phones on mobile data, or laptops at another location, the WebSocket port (47825) must be reachable from the internet. Pick **one** of the methods below.

> ⚠️ Before exposing anything: set a strong `OFFICE_SPACE_ADMIN_KEY` (see [Security checklist](#security-checklist)). Prefer a method that gives you **TLS (`wss://`)** — Methods A and C do; raw port-forwarding (D) does not.

### Method A — Cloudflare Tunnel (recommended)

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

### Method B — Tailscale (most private)

A WireGuard mesh VPN. Your devices and the node join the same private network; nothing is exposed publicly. Best when all devices are yours.

```bash
# Install Tailscale on the node machine AND on each device, sign into the same tailnet.
tailscale up
tailscale ip -4          # → e.g. 100.101.102.103
```

Run the node normally, then point the app at `ws://100.101.102.103:47825/ws`. No firewall changes, no public exposure. (Devices need the Tailscale app installed and connected.)

### Method C — VPS reverse proxy (full control)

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

### Method D — Router port-forward (simplest, least secure)

Forward an external port on your router to the node machine. **No TLS** (`ws://`), needs a static IP or dynamic DNS, and exposes the port directly. Fine for a quick LAN-to-WAN test, not recommended for production.

1. Give the node machine a static LAN IP (e.g. `192.168.1.168`).
2. On your router, forward external `47825/TCP` → `192.168.1.168:47825`.
3. Find your public IP (`curl ifconfig.me`) or set up dynamic DNS (No-IP, DuckDNS).
4. App URL: `ws://<public-ip-or-ddns>:47825/ws`.

| Method | TLS | Public IP needed | Behind CGNAT | Effort |
|--------|-----|------------------|--------------|--------|
| A — Cloudflare Tunnel | ✅ `wss://` | ❌ | ✅ works | Low |
| B — Tailscale | ✅ (VPN) | ❌ | ✅ works | Low |
| C — VPS + nginx | ✅ `wss://` | ✅ (the VPS) | n/a | Medium |
| D — Port-forward | ❌ `ws://` | ✅ | ❌ fails | Low |

---

## Pointing the app at your node

On each SwiftDrop device:

1. Open **Settings → Office Space Node**.
2. Toggle **Use Custom Node** on.
3. Enter the node's WebSocket URL:
   - Internet (Cloudflare/VPS): `wss://node.yourdomain.com/ws`
   - LAN / Tailscale: `ws://<ip>:47825/ws`
4. Save. The device reconnects through your node (Air Mode now routes via the node).

> Requires a Business plan or higher on the device's organisation — the same plan that lets you run the node.

---

## Configuration reference

Every setting can be passed as a **CLI flag** or an **environment variable**. Flags win over env vars; env vars win over defaults.

| Flag | Env var | Default | Description |
|------|---------|---------|-------------|
| `--org-key` | `OFFICE_SPACE_ORG_KEY` | — | Organisation API key (required in online mode) |
| `--mode` | `OFFICE_SPACE_MODE` | `primary` | `primary` or `branch` |
| `--host` | `OFFICE_SPACE_HOST` | — | Public hostname/IP advertised to Zashiron & devices |
| `--port` | `OFFICE_SPACE_PORT` | `47825` | WebSocket relay port |
| `--mgmt-port` | `OFFICE_SPACE_MGMT_PORT` | `47826` | Management API port (keep private) |
| `--admin-key` | `OFFICE_SPACE_ADMIN_KEY` | — | Secret for `POST /admin/kick/:id` |
| `--primary-url` | `OFFICE_SPACE_PRIMARY_URL` | — | Primary node WS URL (branch mode only) |
| `--license-file` | `OFFICE_SPACE_LICENSE_FILE` | — | Path to `.zlic` file (enables air-gapped mode) |
| `--node-id-file` | `OFFICE_SPACE_NODE_ID_FILE` | `node-id` | File that persists the node UUID |
| `--api-url` | `OFFICE_SPACE_API_URL` | `https://zashiron.org` | Zashiron API base URL |
| `--version` | — | — | Print version and exit |

> **Valid port range is 1–65535.** Values like `80840` are invalid and the OS will reject them. Common choices: `47825` (default), `8080`, `443` (behind a proxy).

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

The `zlic_public.pem` shipped in the archive is the key the node uses to verify the signature — keep it next to the binary.

---

## Running as a background service

The archives include `install-service` helpers. You can also set it up manually.

### Linux — systemd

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

### macOS — launchd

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

### Windows — service via NSSM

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

---

## Branch mode (multi-site)

Run a **primary** node at HQ and **branch** nodes at remote offices. Branch nodes transparently proxy every device connection to the primary, so the primary handles all routing and no app changes are needed.

```bash
# Primary (HQ) — must be reachable by the branches
./office-space-node --mode primary --host hq.example.com --org-key <key>

# Branch (remote office)
./office-space-node --mode branch \
  --primary-url wss://hq.example.com/ws \
  --host branch1.example.com \
  --org-key <key>
```

Devices at a branch connect to their local branch node; traffic flows branch → primary → destination.

---

## Management & monitoring API

The management server (port **47826**, keep it private) exposes:

| Method & path | Auth | Description |
|---------------|------|-------------|
| `GET /health` | none | `{"ok":true,"nodeId":...}` liveness probe |
| `GET /status` | none | nodeId, mode, version, uptime, connected device count |
| `GET /connections` | none | List of connected devices (id, platform, name, since) |
| `POST /admin/kick/:deviceId` | `X-Admin-Key` | Force-disconnect a device |

```bash
curl http://localhost:47826/status
curl -X POST -H "X-Admin-Key: $OFFICE_SPACE_ADMIN_KEY" \
  http://localhost:47826/admin/kick/<device-uuid>
```

The relay port also serves `POST /admin/kick/:deviceId` so the Zashiron dashboard can remotely kick a device — this is why setting `--admin-key` matters when the node is internet-facing.

---

## Auto-update

In online mode the node checks for a newer release on every heartbeat (every 6 h). If the Zashiron API advertises a newer version for your platform, the node downloads it, verifies its SHA-256, atomically replaces itself, and restarts — no manual intervention. Check the running version any time with:

```bash
./office-space-node --version
```

Air-gapped nodes never auto-update; replace the binary manually.

---

## Security checklist

- [ ] **Set `OFFICE_SPACE_ADMIN_KEY`** to a strong random value (`openssl rand -hex 32`). Without it, the `/admin/kick` endpoint is unauthenticated.
- [ ] **Firewall port 47826** (management) to your admin machines only — never expose it publicly.
- [ ] **Use TLS** for internet exposure (Cloudflare Tunnel or nginx + Let's Encrypt → `wss://`). Avoid plain `ws://` over the internet.
- [ ] **Keep `.env` private** — it holds your org key. It's git-ignored by default; never commit it.
- [ ] **Run as a non-root/limited user** (the systemd unit uses `DynamicUser=yes`).
- [ ] **Restrict port 47825** with the firewall to the networks/tunnels that actually need it.

---

## Troubleshooting

**`license error: registration failed (HTTP 500)`**
A server-side error during registration. The message now includes the underlying cause. Most common: a Zashiron-side database misconfiguration — contact support@zashiron.org with the full error line.

**`registration denied (plan too low)`**
Your organisation isn't on Business or higher. Upgrade at zashiron.org/pricing.

**`license error: ... HTTP 401`**
The org key is wrong or empty. Copy it again from the dashboard (Settings → API Key).

**`telemetry push failed: context deadline exceeded`**
Harmless — telemetry is best-effort stats and retries on the next 60 s tick. Only a problem if it happens *every* cycle (check the node's outbound internet).

**Devices can't connect / "site can't be reached"**
- Confirm the node shows `WebSocket server listening on :47825`.
- From a device, test reachability: `curl http://<host>:47825/ws` should return an HTTP 400 (it's a WS endpoint) — that means it's reachable. A timeout means a firewall/exposure problem; revisit [Exposing the node](#exposing-the-node-to-the-internet).
- Using `wss://`? The proxy/tunnel must forward the WebSocket `Upgrade` header (see Method C nginx config).

**Port binding fails**
Another process is using 47825/47826, or you passed an out-of-range port. Pick a free port in 1–65535.

**Node exits after `subscription lapsed`**
The plan was downgraded/cancelled. The node shuts down gracefully once the API reports the subscription is no longer valid.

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

---

## Support

- **Dashboard:** https://zashiron.org/dashboard/nodes
- **Email:** support@zashiron.org
- **Status:** https://zashiron.org/status

© Zashiron Ltd — SwiftDrop Office Space Node
