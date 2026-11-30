#!/usr/bin/env bash
set -euo pipefail

if [[ $EUID -ne 0 ]]; then echo "Run with sudo: sudo bash install-node-agent.sh"; exit 1; fi
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
[[ -x "$ROOT/amin-node-agent" ]] || { echo "Missing bundled amin-node-agent binary." >&2; exit 1; }
command -v systemctl >/dev/null 2>&1 || { echo "systemd is required." >&2; exit 1; }
command -v openssl >/dev/null 2>&1 || { echo "openssl is required to generate the Agent token." >&2; exit 1; }

XRAY_CONFIG="/usr/local/etc/xray/config.json"
XRAY_BINARY="${AMIN_XRAY_BINARY:-/usr/local/bin/xray}"
XRAY_SERVICE="${AMIN_XRAY_SERVICE:-xray}"
LISTEN="${AMIN_NODE_LISTEN:-127.0.0.1:8787}"
ALLOW_PUBLIC="${AMIN_NODE_ALLOW_PUBLIC:-no}"
[[ -f "$XRAY_CONFIG" ]] || { echo "Xray config not found: $XRAY_CONFIG" >&2; exit 1; }
[[ -x "$XRAY_BINARY" ]] || { echo "Xray executable not found: $XRAY_BINARY" >&2; exit 1; }
systemctl cat "$XRAY_SERVICE.service" >/dev/null 2>&1 || { echo "Xray systemd service not found: $XRAY_SERVICE.service" >&2; exit 1; }

install -d -o root -g root -m 0755 /opt/amin-node-agent
install -d -o root -g root -m 0700 /etc/amin-node-agent
install -d -o root -g root -m 0755 /etc/systemd/system/amin-node-agent.service.d
install -m 0755 "$ROOT/amin-node-agent" /opt/amin-node-agent/amin-node-agent
install -m 0644 "$ROOT/amin-node-agent.service" /etc/systemd/system/amin-node-agent.service

if [[ ! -s /etc/amin-node-agent/agent.env ]]; then
  TOKEN="$(openssl rand -hex 32)"
  umask 077
  cat > /etc/amin-node-agent/agent.env <<EOF
AMIN_NODE_TOKEN=$TOKEN
AMIN_NODE_LISTEN=$LISTEN
AMIN_XRAY_CONFIG=$XRAY_CONFIG
AMIN_XRAY_BINARY=$XRAY_BINARY
AMIN_XRAY_SERVICE=$XRAY_SERVICE
AMIN_NODE_ALLOW_PUBLIC=$ALLOW_PUBLIC
EOF
  chmod 0600 /etc/amin-node-agent/agent.env
else
  echo "Existing Agent credentials/configuration preserved."
fi

cat > /etc/systemd/system/amin-node-agent.service.d/xray-config.conf <<EOF
[Service]
ReadWritePaths=/usr/local/etc/xray
EOF
chmod 0644 /etc/systemd/system/amin-node-agent.service.d/xray-config.conf

systemctl daemon-reload
systemctl enable --now amin-node-agent.service
systemctl is-active --quiet amin-node-agent.service || { systemctl --no-pager status amin-node-agent.service; exit 1; }

if grep -q '^AMIN_NODE_TOKEN=' /etc/amin-node-agent/agent.env; then
  TOKEN="$(sed -n 's/^AMIN_NODE_TOKEN=//p' /etc/amin-node-agent/agent.env | tail -n1)"
  echo
  echo "AMIN Node Agent installed and running."
  echo "Agent token (copy into AMIN PANEL; shown again only by reading root-only config):"
  echo "$TOKEN"
  echo "Listen address: $(sed -n 's/^AMIN_NODE_LISTEN=//p' /etc/amin-node-agent/agent.env | tail -n1)"
fi
