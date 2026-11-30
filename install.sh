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
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
BACKUP_DIR="/var/backups/amin-panel/$STAMP"
if [[ -e /opt/amin-panel/amin-panel || -d /opt/amin-panel/web || -e /etc/systemd/system/amin-panel.service ]]; then
  install -d -o root -g root -m 0700 "$BACKUP_DIR"
  [[ ! -e /opt/amin-panel/amin-panel ]] || cp -a /opt/amin-panel/amin-panel "$BACKUP_DIR/amin-panel"
  [[ ! -d /opt/amin-panel/web ]] || cp -a /opt/amin-panel/web "$BACKUP_DIR/web"
  [[ ! -e /etc/systemd/system/amin-panel.service ]] || cp -a /etc/systemd/system/amin-panel.service "$BACKUP_DIR/amin-panel.service"
  echo "Previous installation backed up to: $BACKUP_DIR"
fi

install -d -o root -g root -m 0755 /opt/amin-panel
install -d -o amin-panel -g amin-panel -m 0750 /var/lib/amin-panel
install -o root -g root -m 0755 "$BIN" /opt/amin-panel/amin-panel
rm -rf /opt/amin-panel/web
cp -a "$ROOT/web" /opt/amin-panel/web
chown -R root:root /opt/amin-panel
install -o root -g root -m 0644 "$ROOT/systemd/amin-panel.service" /etc/systemd/system/amin-panel.service
systemctl daemon-reload
systemctl enable amin-panel.service
if systemctl is-active --quiet amin-panel.service; then
  systemctl restart amin-panel.service
else
  systemctl start amin-panel.service
fi
systemctl --no-pager --full status amin-panel.service
echo "AMIN PANEL installed. Reverse-proxy http://127.0.0.1:8090 with TLS before public exposure."
