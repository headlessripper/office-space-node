#!/usr/bin/env bash
# install-service.sh - install the Office Space Node as a systemd service (Linux).
#
# Run from the extracted release folder with sudo:
#   sudo ./install-service.sh
#
# It copies the binary + accessories to /opt/office-space-node, installs a
# hardened systemd unit, and enables it. Configure /opt/office-space-node/.env
# (copy from .env.example) BEFORE or AFTER - then `sudo systemctl restart office-space-node`.
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then
  echo "Please run as root: sudo ./install-service.sh" >&2
  exit 1
fi

SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEST="/opt/office-space-node"
UNIT="/etc/systemd/system/office-space-node.service"

echo "[install] copying files to $DEST"
mkdir -p "$DEST"
install -m 0755 "$SRC/office-space-node" "$DEST/office-space-node"
[ -f "$SRC/zlic_public.pem" ] && install -m 0644 "$SRC/zlic_public.pem" "$DEST/zlic_public.pem"
[ -f "$SRC/.env.example" ]    && install -m 0644 "$SRC/.env.example"    "$DEST/.env.example"
# Don't overwrite an existing .env
if [ ! -f "$DEST/.env" ] && [ -f "$SRC/.env" ]; then
  install -m 0600 "$SRC/.env" "$DEST/.env"
fi

echo "[install] writing systemd unit $UNIT"
cat > "$UNIT" <<'EOF'
[Unit]
Description=Office Space Node (SwiftDrop relay)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=/opt/office-space-node
EnvironmentFile=-/opt/office-space-node/.env
ExecStart=/opt/office-space-node/office-space-node
Restart=always
RestartSec=5
DynamicUser=yes
NoNewPrivileges=yes
ProtectSystem=strict
ReadWritePaths=/opt/office-space-node

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable office-space-node

if [ -f "$DEST/.env" ]; then
  systemctl restart office-space-node
  echo "[install] service started. Logs: journalctl -fu office-space-node"
else
  echo "[install] service enabled but NOT started - create $DEST/.env first:"
  echo "          sudo cp $DEST/.env.example $DEST/.env && sudo nano $DEST/.env"
  echo "          sudo systemctl start office-space-node"
fi
