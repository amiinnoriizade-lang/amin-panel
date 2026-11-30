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
HAD_BIN=0; HAD_WEB=0; HAD_UNIT=0; WAS_ACTIVE=0; WAS_ENABLED=0
[[ ! -e /opt/amin-panel/amin-panel ]] || HAD_BIN=1
[[ ! -d /opt/amin-panel/web ]] || HAD_WEB=1
[[ ! -e /etc/systemd/system/amin-panel.service ]] || HAD_UNIT=1
systemctl is-active --quiet amin-panel.service && WAS_ACTIVE=1 || true
systemctl is-enabled --quiet amin-panel.service && WAS_ENABLED=1 || true
if [[ $HAD_BIN -eq 1 || $HAD_WEB -eq 1 || $HAD_UNIT -eq 1 ]]; then
  install -d -o root -g root -m 0700 "$BACKUP_DIR"
  [[ ! -e /opt/amin-panel/amin-panel ]] || cp -a /opt/amin-panel/amin-panel "$BACKUP_DIR/amin-panel"
  [[ ! -d /opt/amin-panel/web ]] || cp -a /opt/amin-panel/web "$BACKUP_DIR/web"
  [[ ! -e /etc/systemd/system/amin-panel.service ]] || cp -a /etc/systemd/system/amin-panel.service "$BACKUP_DIR/amin-panel.service"
  echo "Previous installation backed up to: $BACKUP_DIR"
fi

install -d -o root -g root -m 0755 /opt/amin-panel
install -d -o root -g amin-panel -m 0750 /etc/amin-panel
if [[ ! -e /etc/amin-panel/engine.env ]]; then
  install -o root -g amin-panel -m 0640 /dev/null /etc/amin-panel/engine.env
else
  chown root:amin-panel /etc/amin-panel/engine.env
  chmod 0640 /etc/amin-panel/engine.env
fi
install -d -o amin-panel -g amin-panel -m 0750 /var/lib/amin-panel
install -o root -g root -m 0755 "$BIN" /opt/amin-panel/amin-panel
rm -rf /opt/amin-panel/web
cp -a "$ROOT/web" /opt/amin-panel/web
chown -R root:root /opt/amin-panel
install -o root -g root -m 0644 "$ROOT/systemd/amin-panel.service" /etc/systemd/system/amin-panel.service
systemctl daemon-reload
systemctl enable amin-panel.service
START_OK=0
if [[ $WAS_ACTIVE -eq 1 ]]; then
  systemctl restart amin-panel.service && START_OK=1 || true
else
  systemctl start amin-panel.service && START_OK=1 || true
fi

if [[ $START_OK -ne 1 ]] || ! systemctl is-active --quiet amin-panel.service; then
  echo "New panel failed to start; restoring the previous installation." >&2
  systemctl stop amin-panel.service >/dev/null 2>&1 || true
  if [[ -d "$BACKUP_DIR" ]]; then
    if [[ $HAD_BIN -eq 1 ]]; then cp -a "$BACKUP_DIR/amin-panel" /opt/amin-panel/amin-panel; else rm -f /opt/amin-panel/amin-panel; fi
    if [[ $HAD_WEB -eq 1 ]]; then rm -rf /opt/amin-panel/web; cp -a "$BACKUP_DIR/web" /opt/amin-panel/web; else rm -rf /opt/amin-panel/web; fi
    if [[ $HAD_UNIT -eq 1 ]]; then cp -a "$BACKUP_DIR/amin-panel.service" /etc/systemd/system/amin-panel.service; else rm -f /etc/systemd/system/amin-panel.service; fi
  else
    rm -f /opt/amin-panel/amin-panel /etc/systemd/system/amin-panel.service
    rm -rf /opt/amin-panel/web
  fi
  systemctl daemon-reload
  if [[ $HAD_UNIT -eq 1 && $WAS_ENABLED -eq 1 ]]; then systemctl enable amin-panel.service >/dev/null 2>&1 || true; else systemctl disable amin-panel.service >/dev/null 2>&1 || true; fi
  if [[ $HAD_UNIT -eq 1 && $WAS_ACTIVE -eq 1 ]]; then systemctl start amin-panel.service || true; fi
  echo "Rollback attempted. Previous files: $BACKUP_DIR" >&2
  exit 1
fi

systemctl --no-pager --full status amin-panel.service
echo "AMIN PANEL installed. Reverse-proxy http://127.0.0.1:8090 with TLS before public exposure."
