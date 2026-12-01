#!/usr/bin/env bash
set -euo pipefail

if [[ $EUID -ne 0 ]]; then echo "Run with sudo: sudo bash install.sh"; exit 1; fi
for command_name in curl python3; do command -v "$command_name" >/dev/null 2>&1 || { apt-get update -y && apt-get install -y "$command_name"; }; done
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# A one-command public installer downloads the matching, self-contained release
# bundle. Running from a source checkout with locally built binaries skips this.
if [[ ! -x "$ROOT/amin-panel" && ! -x "$ROOT/dist/amin-panel" && "${AMIN_INSTALL_BUNDLE:-0}" != "1" ]]; then
  command -v curl >/dev/null 2>&1 || { apt-get update -y && apt-get install -y curl; }
  command -v python3 >/dev/null 2>&1 || { apt-get update -y && apt-get install -y python3; }
  command -v systemctl >/dev/null 2>&1 || { echo "systemd is required for the standalone services." >&2; exit 1; }
  case "$(uname -m)" in
    x86_64|amd64) ARCH=amd64 ;;
    aarch64|arm64) echo "ARM64 release bundle is not published yet." >&2; exit 1 ;;
    *) echo "Unsupported architecture: $(uname -m)" >&2; exit 1 ;;
  esac
  TMP="$(mktemp -d)"
  trap 'rm -rf "$TMP"' EXIT
  URL="https://github.com/amiinnoriizade-lang/amin-panel/releases/latest/download/amin-panel-linux-${ARCH}.tar.gz"
  echo "Downloading the standalone AMIN PANEL + AminUI engine bundle..."
  curl -fL --retry 3 "$URL" -o "$TMP/amin-panel.tar.gz"
  curl -fL --retry 3 "https://github.com/amiinnoriizade-lang/amin-panel/releases/latest/download/SHA256SUMS" -o "$TMP/SHA256SUMS"
  EXPECTED_SUM="$(awk '$2 == "amin-panel-linux-amd64.tar.gz" {print $1}' "$TMP/SHA256SUMS")"
  [[ "$EXPECTED_SUM" =~ ^[a-fA-F0-9]{64}$ ]] || { echo "Release checksum entry is missing." >&2; exit 1; }
  printf '%s  %s\n' "$EXPECTED_SUM" "$TMP/amin-panel.tar.gz" | sha256sum -c -
  tar -xzf "$TMP/amin-panel.tar.gz" -C "$TMP"
  BUNDLE="$(find "$TMP" -mindepth 1 -maxdepth 1 -type d -name 'amin-panel-*' -print -quit)"
  [[ -n "$BUNDLE" && -x "$BUNDLE/amin-panel" && -x "$BUNDLE/engine/amin-vpn-engine" && -s "$BUNDLE/engine/amin-vpn-engine.sha256" ]] || { echo "Invalid release bundle: panel, VPN engine or engine checksum missing." >&2; exit 1; }
  (cd "$BUNDLE/engine" && sha256sum -c amin-vpn-engine.sha256)
  set +e
  env AMIN_INSTALL_BUNDLE=1 bash "$BUNDLE/install.sh"
  INSTALL_STATUS=$?
  set -e
  rm -rf "$TMP"
  exit "$INSTALL_STATUS"
fi
BIN="$ROOT/amin-panel"
if [[ ! -x "$BIN" ]]; then BIN="$ROOT/dist/amin-panel"; fi
if [[ ! -x "$BIN" ]]; then
  echo "Missing dist/amin-panel. Build first with: make build"
  exit 1
fi
ENGINE_BIN="$ROOT/engine/amin-vpn-engine"
if [[ ! -x "$ENGINE_BIN" ]]; then
  echo "Missing bundled engine/amin-vpn-engine. This installer requires the standalone release bundle."
  exit 1
fi
if [[ ! -d "$ROOT/web" ]]; then echo "Missing web/ assets"; exit 1; fi

id amin-panel >/dev/null 2>&1 || useradd --system --home-dir /var/lib/amin-panel --create-home --shell /usr/sbin/nologin amin-panel
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
BACKUP_DIR="/var/backups/amin-panel/$STAMP"
HAD_BIN=0; HAD_WEB=0; HAD_UNIT=0; HAD_ENGINE=0; HAD_ENGINE_UNIT=0; HAD_DATA=0; HAD_CONFIG=0; WAS_ACTIVE=0; WAS_ENABLED=0; ENGINE_WAS_ACTIVE=0; ENGINE_WAS_ENABLED=0
[[ ! -e /opt/amin-panel/amin-panel ]] || HAD_BIN=1
[[ ! -d /opt/amin-panel/web ]] || HAD_WEB=1
[[ ! -e /etc/systemd/system/amin-panel.service ]] || HAD_UNIT=1
[[ ! -e /opt/amin-panel/engine/amin-vpn-engine ]] || HAD_ENGINE=1
[[ ! -e /etc/systemd/system/amin-panel-engine.service ]] || HAD_ENGINE_UNIT=1
[[ ! -d /var/lib/amin-panel ]] || HAD_DATA=1
[[ ! -d /etc/amin-panel ]] || HAD_CONFIG=1
systemctl is-active --quiet amin-panel.service && WAS_ACTIVE=1 || true
systemctl is-enabled --quiet amin-panel.service && WAS_ENABLED=1 || true
systemctl is-active --quiet amin-panel-engine.service && ENGINE_WAS_ACTIVE=1 || true
systemctl is-enabled --quiet amin-panel-engine.service && ENGINE_WAS_ENABLED=1 || true
if [[ $HAD_BIN -eq 1 || $HAD_WEB -eq 1 || $HAD_UNIT -eq 1 || $HAD_ENGINE -eq 1 || $HAD_ENGINE_UNIT -eq 1 || $HAD_DATA -eq 1 || $HAD_CONFIG -eq 1 ]]; then
  install -d -o root -g root -m 0700 "$BACKUP_DIR"
  [[ ! -e /opt/amin-panel/amin-panel ]] || cp -a /opt/amin-panel/amin-panel "$BACKUP_DIR/amin-panel"
  [[ ! -d /opt/amin-panel/web ]] || cp -a /opt/amin-panel/web "$BACKUP_DIR/web"
  [[ ! -e /etc/systemd/system/amin-panel.service ]] || cp -a /etc/systemd/system/amin-panel.service "$BACKUP_DIR/amin-panel.service"
  [[ ! -e /opt/amin-panel/engine/amin-vpn-engine ]] || { install -d "$BACKUP_DIR/engine"; cp -a /opt/amin-panel/engine/amin-vpn-engine "$BACKUP_DIR/engine/amin-vpn-engine"; }
  [[ ! -e /etc/systemd/system/amin-panel-engine.service ]] || cp -a /etc/systemd/system/amin-panel-engine.service "$BACKUP_DIR/amin-panel-engine.service"
  [[ $HAD_CONFIG -eq 0 ]] || cp -a /etc/amin-panel "$BACKUP_DIR/etc-amin-panel"
  [[ $HAD_DATA -eq 0 ]] || tar -C /var/lib -czf "$BACKUP_DIR/var-lib-amin-panel.tar.gz" amin-panel
  echo "Previous installation and persistent state backed up to: $BACKUP_DIR"
fi

rollback_install() {
  local reason="${1:-unexpected installer failure}"
  trap - ERR
  echo "ERROR: ${reason}; restoring previous AMIN PANEL installation." >&2
  systemctl stop amin-panel.service >/dev/null 2>&1 || true
  systemctl stop amin-panel-engine.service >/dev/null 2>&1 || true
  if [[ -d "$BACKUP_DIR" ]]; then
    if [[ $HAD_BIN -eq 1 ]]; then cp -a "$BACKUP_DIR/amin-panel" /opt/amin-panel/amin-panel; else rm -f /opt/amin-panel/amin-panel; fi
    if [[ $HAD_WEB -eq 1 ]]; then rm -rf /opt/amin-panel/web; cp -a "$BACKUP_DIR/web" /opt/amin-panel/web; else rm -rf /opt/amin-panel/web; fi
    if [[ $HAD_UNIT -eq 1 ]]; then cp -a "$BACKUP_DIR/amin-panel.service" /etc/systemd/system/amin-panel.service; else rm -f /etc/systemd/system/amin-panel.service; fi
    if [[ $HAD_ENGINE -eq 1 ]]; then cp -a "$BACKUP_DIR/engine/amin-vpn-engine" /opt/amin-panel/engine/amin-vpn-engine; else rm -f /opt/amin-panel/engine/amin-vpn-engine; fi
    if [[ $HAD_ENGINE_UNIT -eq 1 ]]; then cp -a "$BACKUP_DIR/amin-panel-engine.service" /etc/systemd/system/amin-panel-engine.service; else rm -f /etc/systemd/system/amin-panel-engine.service; fi
    if [[ $HAD_DATA -eq 1 && -s "$BACKUP_DIR/var-lib-amin-panel.tar.gz" ]]; then rm -rf /var/lib/amin-panel; tar -C /var/lib -xzf "$BACKUP_DIR/var-lib-amin-panel.tar.gz"; else rm -rf /var/lib/amin-panel; fi
    if [[ $HAD_CONFIG -eq 1 && -d "$BACKUP_DIR/etc-amin-panel" ]]; then rm -rf /etc/amin-panel; cp -a "$BACKUP_DIR/etc-amin-panel" /etc/amin-panel; else rm -rf /etc/amin-panel; fi
  else
    rm -f /opt/amin-panel/amin-panel /opt/amin-panel/engine/amin-vpn-engine /etc/systemd/system/amin-panel.service /etc/systemd/system/amin-panel-engine.service
    rm -rf /opt/amin-panel/web
    [[ $HAD_DATA -eq 1 ]] || rm -rf /var/lib/amin-panel
    [[ $HAD_CONFIG -eq 1 ]] || rm -rf /etc/amin-panel
  fi
  systemctl daemon-reload
  if [[ $HAD_ENGINE_UNIT -eq 1 && $ENGINE_WAS_ENABLED -eq 1 ]]; then systemctl enable amin-panel-engine.service >/dev/null 2>&1 || true; else systemctl disable amin-panel-engine.service >/dev/null 2>&1 || true; fi
  if [[ $HAD_ENGINE_UNIT -eq 1 && $ENGINE_WAS_ACTIVE -eq 1 ]]; then systemctl start amin-panel-engine.service || true; fi
  if [[ $HAD_UNIT -eq 1 && $WAS_ENABLED -eq 1 ]]; then systemctl enable amin-panel.service >/dev/null 2>&1 || true; else systemctl disable amin-panel.service >/dev/null 2>&1 || true; fi
  if [[ $HAD_UNIT -eq 1 && $WAS_ACTIVE -eq 1 ]]; then systemctl start amin-panel.service || true; fi
  echo "Rollback attempted. Previous files and state: $BACKUP_DIR" >&2
  exit 1
}
trap 'rollback_install "command failed at line $LINENO"' ERR
systemctl stop amin-panel.service >/dev/null 2>&1 || true
systemctl stop amin-panel-engine.service >/dev/null 2>&1 || true

install -d -o root -g root -m 0755 /opt/amin-panel
install -d -o root -g root -m 0755 /opt/amin-panel/engine
install -d -o root -g root -m 0750 /var/lib/amin-panel/engine
install -d -o root -g root -m 0750 /var/lib/amin-panel/engine/bin
install -d -o root -g root -m 0750 /var/log/amin-panel/engine
install -d -o root -g amin-panel -m 0750 /etc/amin-panel
if [[ ! -e /etc/amin-panel/shop.env ]]; then
  SHOP_TOKEN="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
  umask 077
  cat > /etc/amin-panel/shop.env <<EOF
AMIN_TELEGRAM_SHOP_TOKEN=${SHOP_TOKEN}
AMIN_PANEL_PUBLIC_URL=
EOF
  chown root:amin-panel /etc/amin-panel/shop.env
  chmod 0640 /etc/amin-panel/shop.env
  echo "Telegram shop API token (save this for the sales bot): ${SHOP_TOKEN}"
else
  chown root:amin-panel /etc/amin-panel/shop.env
  chmod 0640 /etc/amin-panel/shop.env
fi
if [[ ! -e /etc/amin-panel/engine.env ]]; then
  install -o root -g amin-panel -m 0640 /dev/null /etc/amin-panel/engine.env
else
  chown root:amin-panel /etc/amin-panel/engine.env
  chmod 0640 /etc/amin-panel/engine.env
fi
install -d -o amin-panel -g amin-panel -m 0750 /var/lib/amin-panel
install -o root -g root -m 0755 "$BIN" /opt/amin-panel/amin-panel
install -o root -g root -m 0755 "$ENGINE_BIN" /opt/amin-panel/engine/amin-vpn-engine
rm -rf /opt/amin-panel/web
cp -a "$ROOT/web" /opt/amin-panel/web
chown -R root:root /opt/amin-panel
install -o root -g root -m 0644 "$ROOT/systemd/amin-panel.service" /etc/systemd/system/amin-panel.service
install -o root -g root -m 0644 "$ROOT/systemd/amin-panel-engine.service" /etc/systemd/system/amin-panel-engine.service

# Provision the bundled AminUI engine on first install. Its own admin API is
# bound to loopback only; the AMIN PANEL talks to it through a private session.
if ! grep -q '^AMIN_ENGINE_PASSWORD=.' /etc/amin-panel/engine.env 2>/dev/null; then
  export VPNUI_DB_FOLDER=/var/lib/amin-panel/engine
  export VPNUI_BIN_FOLDER=/var/lib/amin-panel/engine/bin
  export VPNUI_LOG_FOLDER=/var/log/amin-panel/engine
  RANDOM_OUTPUT="$(/opt/amin-panel/engine/amin-vpn-engine --random 2>&1)" || { echo "$RANDOM_OUTPUT" >&2; echo "Could not initialize bundled VPN engine." >&2; exit 1; }
  ENGINE_PASSWORD="$(printf '%s\n' "$RANDOM_OUTPUT" | sed -n 's/^[[:space:]]*Password:[[:space:]]*//p' | tail -n1)"
  [[ -n "$ENGINE_PASSWORD" ]] || { echo "$RANDOM_OUTPUT" >&2; echo "Could not read generated engine password." >&2; exit 1; }
  /opt/amin-panel/engine/amin-vpn-engine setting --listenIP 127.0.0.1
  ENGINE_INFO="$(/opt/amin-panel/engine/amin-vpn-engine info --json)"
  ENGINE_USERNAME="$(printf '%s' "$ENGINE_INFO" | python3 -c 'import json,sys; print(json.load(sys.stdin)["username"])')"
  ENGINE_PORT="$(printf '%s' "$ENGINE_INFO" | python3 -c 'import json,sys; print(json.load(sys.stdin)["port"])')"
  ENGINE_PATH="$(printf '%s' "$ENGINE_INFO" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("webBasePath","/"))')"
  ENGINE_LISTEN="$(printf '%s' "$ENGINE_INFO" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("listenIP",""))')"
  [[ "$ENGINE_LISTEN" == "127.0.0.1" ]] || { echo "Refusing to expose the bundled engine management API: loopback bind was not applied." >&2; exit 1; }
  [[ "$ENGINE_PATH" == /* ]] || ENGINE_PATH="/$ENGINE_PATH"
  ENGINE_BASE="http://127.0.0.1:${ENGINE_PORT}${ENGINE_PATH}"
  umask 077
  cat > /etc/amin-panel/engine.env <<EOF
AMIN_ENGINE_BASE_URL=${ENGINE_BASE}
AMIN_ENGINE_USERNAME=${ENGINE_USERNAME}
AMIN_ENGINE_PASSWORD=${ENGINE_PASSWORD}
EOF
  chown root:amin-panel /etc/amin-panel/engine.env
  chmod 0640 /etc/amin-panel/engine.env
fi

# Enforce loopback binding on every install/upgrade, including an existing engine DB.
export VPNUI_DB_FOLDER=/var/lib/amin-panel/engine
export VPNUI_BIN_FOLDER=/var/lib/amin-panel/engine/bin
export VPNUI_LOG_FOLDER=/var/log/amin-panel/engine
/opt/amin-panel/engine/amin-vpn-engine setting --listenIP 127.0.0.1
ENGINE_LISTEN="$(/opt/amin-panel/engine/amin-vpn-engine info --json | python3 -c 'import json,sys; print(json.load(sys.stdin).get("listenIP",""))')"
[[ "$ENGINE_LISTEN" == "127.0.0.1" ]] || { echo "Bundled engine API is not restricted to loopback; refusing to start." >&2; exit 1; }

systemctl daemon-reload
systemctl enable amin-panel-engine.service amin-panel.service

START_OK=0
if [[ $ENGINE_WAS_ACTIVE -eq 1 ]]; then systemctl restart amin-panel-engine.service || true; else systemctl start amin-panel-engine.service || true; fi
if [[ $WAS_ACTIVE -eq 1 ]]; then
  systemctl restart amin-panel.service && START_OK=1 || true
else
  systemctl start amin-panel.service && START_OK=1 || true
fi

if [[ $START_OK -ne 1 ]] || ! systemctl is-active --quiet amin-panel.service || ! systemctl is-active --quiet amin-panel-engine.service; then
  rollback_install "new panel or engine service failed to start"
fi

HEALTH_OK=0
for attempt in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:8090/api/v1/health 2>/dev/null | python3 -c 'import json,sys; d=json.load(sys.stdin); raise SystemExit(0 if d.get("ok") is True else 1)' 2>/dev/null; then
    if curl -fsS http://127.0.0.1:8090/api/v1/health/engine 2>/dev/null | python3 -c 'import json,sys; d=json.load(sys.stdin); raise SystemExit(0 if d.get("engineConnected") is True else 1)' 2>/dev/null; then HEALTH_OK=1; break; fi
  fi
  sleep 1
done
if [[ $HEALTH_OK -ne 1 ]]; then rollback_install "panel health or engine bridge verification failed"; fi
systemctl --no-pager --full status amin-panel-engine.service
systemctl --no-pager --full status amin-panel.service
trap - ERR
echo "AMIN PANEL installed independently with its bundled AminUI VPN engine. Reverse-proxy http://127.0.0.1:8090 with TLS before public exposure."
