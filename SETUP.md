# Office Space Node — Setup Guide

A self-hosted WebSocket relay that keeps SwiftDrop traffic inside your private
network. Devices connect to this node instead of the Zashiron cloud relay.

## Requirements

- Linux, macOS, or Windows server
- Port **47825** open to devices (TCP / WebSocket)
- Port **47826** firewalled to your admin workstations only
- Outbound HTTPS to `zashiron.org` (online mode only; not required in air-gapped mode)

---

## Quick Start — Online Mode (recommended)

1. **Copy `.env.example` → `.env`** and fill in your values:
   ```
   OFFICE_SPACE_ORG_KEY=<your org API key from Zashiron dashboard>
   OFFICE_SPACE_HOST=node.example.com
   OFFICE_SPACE_ADMIN_KEY=<random secret — openssl rand -hex 32>
   ```

2. **Run the binary** (Linux/macOS):
   ```bash
   chmod +x office-space-node
   source .env && ./office-space-node
   ```
   Windows:
   ```powershell
   # Load .env manually or use the env vars directly
   $env:OFFICE_SPACE_ORG_KEY="..."; .\office-space-node.exe
   ```

3. **Point SwiftDrop devices** at this node via  
   **Settings → Office Space Node → Node WebSocket URL**:  
   `ws://node.example.com:47825/ws`

---

## Air-Gapped / On-Premise Mode

For networks with no outbound internet access, use a signed `.zlic` license file:

1. Receive your `.zlic` file from Zashiron (or generate it with `sign-license`).
2. Copy it to the server, e.g. `/etc/office-space/license.zlic`.
3. Run:
   ```bash
   ./office-space-node --license-file /etc/office-space/license.zlic \
                        --host node.lan \
                        --admin-key <secret>
   ```
   The node will **never contact Zashiron**. License validity is enforced by
   the expiry date embedded in the `.zlic` file.

---

## Running as a System Service

### Linux — systemd

```ini
# /etc/systemd/system/office-space-node.service
[Unit]
Description=Office Space Node (SwiftDrop relay)
After=network.target

[Service]
Type=simple
EnvironmentFile=/etc/office-space/.env
ExecStart=/usr/local/bin/office-space-node
Restart=always
RestartSec=5
User=nobody

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable --now office-space-node
sudo journalctl -fu office-space-node
```

### macOS — launchd

```xml
<!-- ~/Library/LaunchAgents/org.zashiron.office-space-node.plist -->
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"
  "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>             <string>org.zashiron.office-space-node</string>
  <key>ProgramArguments</key>  <array><string>/usr/local/bin/office-space-node</string></array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>OFFICE_SPACE_ORG_KEY</key>   <string>YOUR_KEY_HERE</string>
    <key>OFFICE_SPACE_HOST</key>      <string>node.example.com</string>
    <key>OFFICE_SPACE_ADMIN_KEY</key> <string>YOUR_ADMIN_SECRET</string>
  </dict>
  <key>RunAtLoad</key>  <true/>
  <key>KeepAlive</key>  <true/>
</dict>
</plist>
```

```bash
launchctl load ~/Library/LaunchAgents/org.zashiron.office-space-node.plist
```

### Windows — NSSM (Non-Sucking Service Manager)

```powershell
# Install NSSM first: choco install nssm
nssm install OfficeSpaceNode "C:\office-space-node\office-space-node.exe"
nssm set OfficeSpaceNode AppEnvironmentExtra `
  "OFFICE_SPACE_ORG_KEY=..." `
  "OFFICE_SPACE_HOST=..." `
  "OFFICE_SPACE_ADMIN_KEY=..."
nssm start OfficeSpaceNode
```

---

## Branch Mode (multi-site)

Run a **primary** node at HQ and **branch** nodes at remote offices.
Branch nodes transparently proxy all traffic to the primary — no hub awareness needed.

```bash
# Primary (HQ)
./office-space-node --mode primary --host hq.example.com --org-key <key>

# Branch (remote office)
./office-space-node --mode branch \
                    --primary-url ws://hq.example.com:47825/ws \
                    --host branch1.example.com \
                    --org-key <key>
```

---

## Management API

The management server on port **47826** exposes:

| Endpoint | Description |
|---|---|
| `GET /health` | `{"ok":true}` — liveness probe |
| `GET /status` | nodeId, mode, version, uptime, connected device count |
| `GET /connections` | List of connected device IDs |
| `POST /admin/kick/:deviceId` | Disconnect a device (requires `X-Admin-Key` header) |

---

## Support

- Dashboard: https://zashiron.org/dashboard/nodes
- Email: support@zashiron.org
- Slack: Your dedicated support channel (Enterprise plan)
