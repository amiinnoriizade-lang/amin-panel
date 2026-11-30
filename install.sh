#!/usr/bin/env bash
set -euo pipefail

if [[ $EUID -ne 0 ]]; then echo "Run with sudo: sudo bash install.sh"; exit 1; fi
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN="$ROOT/amin-panel"
if [[ ! -x "$BIN" ]]; then BIN="$ROOT/dist/amin-panel"; fi
if [[ ! -x "$BIN" ]]; then
  echo "Missing dist/amin-panel. Build first with: make build"
  exit 1
fi
if [[ ! -d "$ROOT/web" ]]; then echo "Missing web/ assets"; exit 1; fi

id amin-panel >/dev/null 2>&1 || useradd --system --home-dir /var/lib/amin-panel --create-home --shell /usr/sbin/nologin amin-panel
install -d -o root -g root -m 0755 /opt/amin-panel
install -d -o amin-panel -g amin-panel -m 0750 /var/lib/amin-panel
install -o root -g root -m 0755 "$BIN" /opt/amin-panel/amin-panel
rm -rf /opt/amin-panel/web
cp -a "$ROOT/web" /opt/amin-panel/web
chown -R root:root /opt/amin-panel
install -o root -g root -m 0644 "$ROOT/systemd/amin-panel.service" /etc/systemd/system/amin-panel.service
systemctl daemon-reload
systemctl enable --now amin-panel.service
systemctl --no-pager --full status amin-panel.service
echo "AMIN PANEL installed. Reverse-proxy http://127.0.0.1:8090 with TLS before public exposure."
