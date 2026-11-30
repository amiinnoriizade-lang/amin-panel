#!/usr/bin/env bash
set -Eeuo pipefail

REPO="amiinnoriizade-lang/amin-panel"
BIN_DIR="/opt/amin-node-agent"
ENV_DIR="/etc/amin-node-agent"
ENV_FILE="$ENV_DIR/agent.env"
UNIT_FILE="/etc/systemd/system/amin-node-agent.service"

if [[ $EUID -ne 0 ]]; then echo "Run as root: curl ... | sudo bash" >&2; exit 1; fi
command -v systemctl >/dev/null 2>&1 || { echo "systemd is required." >&2; exit 1; }
command -v curl >/dev/null 2>&1 || { apt-get update -y && apt-get install -y curl; }
command -v sha256sum >/dev/null 2>&1 || { echo "sha256sum is required." >&2; exit 1; }

case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  *) echo "Unsupported node-agent architecture: $(uname -m). Only amd64 is currently published." >&2; exit 1 ;;
esac

if [[ -z "${AMIN_NODE_TOKEN:-}" ]]; then
  if [[ -r "$ENV_FILE" ]]; then
    # shellcheck disable=SC1090
    source "$ENV_FILE"
  elif [[ -r "$BIN_DIR/agent.env" ]]; then
    # Preserve the token from the earlier AMIN Node Agent layout.
    # shellcheck disable=SC1090
    source "$BIN_DIR/agent.env"
  fi
fi
if [[ -z "${AMIN_NODE_TOKEN:-}" ]]; then
  AMIN_NODE_TOKEN="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
  NEW_TOKEN=1
fi
if [[ ${#AMIN_NODE_TOKEN} -lt 32 ]]; then echo "AMIN_NODE_TOKEN must contain at least 32 characters." >&2; exit 1; fi

NODE_NAME="${NODE_NAME:-$(hostname)}"
AMIN_NODE_LISTEN="${AMIN_NODE_LISTEN:-127.0.0.1:8787}"
AMIN_XRAY_CONFIG="${AMIN_XRAY_CONFIG:-/usr/local/etc/xray/config.json}"
AMIN_XRAY_BINARY="${AMIN_XRAY_BINARY:-/usr/local/bin/xray}"
AMIN_XRAY_SERVICE="${AMIN_XRAY_SERVICE:-xray}"

[[ "$AMIN_NODE_LISTEN" =~ ^(127\\.0\\.0\\.1|localhost):[0-9]{1,5}$ ]] || {
  echo "The standalone installer only permits a loopback listener. Use a private tunnel or a separately configured HTTPS reverse proxy." >&2; exit 1;
}
LISTEN_PORT="${AMIN_NODE_LISTEN##*:}"
(( LISTEN_PORT >= 1 && LISTEN_PORT <= 65535 )) || { echo "Invalid AMIN_NODE_LISTEN port." >&2; exit 1; }
[[ "$AMIN_NODE_TOKEN" =~ ^[A-Za-z0-9._~-]{32,256}$ ]] || { echo "AMIN_NODE_TOKEN must be 32-256 URL-safe characters." >&2; exit 1; }
[[ "$NODE_NAME" != *
[[ -f "$AMIN_XRAY_CONFIG" ]] || { echo "Xray config not found: $AMIN_XRAY_CONFIG (set AMIN_XRAY_CONFIG explicitly)." >&2; exit 1; }
[[ -x "$AMIN_XRAY_BINARY" ]] || { echo "Xray binary not executable: $AMIN_XRAY_BINARY (set AMIN_XRAY_BINARY explicitly)." >&2; exit 1; }
systemctl cat "$AMIN_XRAY_SERVICE" >/dev/null 2>&1 || { echo "Xray systemd unit not found: $AMIN_XRAY_SERVICE (set AMIN_XRAY_SERVICE explicitly)." >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
ASSET="amin-node-agent-linux-$ARCH"
curl -fL --retry 3 "https://github.com/$REPO/releases/latest/download/$ASSET" -o "$TMP/$ASSET"
curl -fL --retry 3 "https://github.com/$REPO/releases/latest/download/SHA256SUMS" -o "$TMP/SHA256SUMS"
EXPECTED="$(awk -v name="dist/$ASSET" '$2 == name {print $1}' "$TMP/SHA256SUMS")"
[[ "$EXPECTED" =~ ^[a-fA-F0-9]{64}$ ]] || { echo "Node-agent checksum is missing from release manifest." >&2; exit 1; }
printf '%s  %s\n' "$EXPECTED" "$TMP/$ASSET" | sha256sum -c -

install -d -o root -g root -m 0755 "$BIN_DIR"
install -d -o root -g root -m 0700 "$ENV_DIR"
install -o root -g root -m 0755 "$TMP/$ASSET" "$BIN_DIR/amin-node-agent"
umask 077
cat > "$ENV_FILE" <<EOF
AMIN_NODE_TOKEN=$AMIN_NODE_TOKEN
NODE_NAME=$NODE_NAME
AMIN_NODE_LISTEN=$AMIN_NODE_LISTEN
AMIN_XRAY_CONFIG=$AMIN_XRAY_CONFIG
AMIN_XRAY_BINARY=$AMIN_XRAY_BINARY
AMIN_XRAY_SERVICE=$AMIN_XRAY_SERVICE
EOF
chown root:root "$ENV_FILE"
chmod 0600 "$ENV_FILE"
cat > "$TMP/amin-node-agent.service" <<'UNIT'
[Unit]
Description=AMIN PANEL remote node agent
Documentation=https://github.com/amiinnoriizade-lang/amin-panel
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
Group=root
EnvironmentFile=/etc/amin-node-agent/agent.env
WorkingDirectory=/opt/amin-node-agent
ExecStart=/opt/amin-node-agent/amin-node-agent
Restart=on-failure
RestartSec=5
LimitNOFILE=1048576
UMask=0077

[Install]
WantedBy=multi-user.target
UNIT
install -o root -g root -m 0644 "$TMP/amin-node-agent.service" "$UNIT_FILE"
systemctl daemon-reload
systemctl enable amin-node-agent.service
systemctl restart amin-node-agent.service
sleep 1
systemctl is-active --quiet amin-node-agent.service || { journalctl -u amin-node-agent.service -n 50 --no-pager >&2; exit 1; }
curl -fsS http://127.0.0.1:8787/health >/dev/null || { echo "Agent service is active but health check failed." >&2; exit 1; }

echo "AMIN Node Agent installed and listening on $AMIN_NODE_LISTEN."
if [[ "${NEW_TOKEN:-0}" == "1" ]]; then
  echo "Save this token now and enter it when registering this node in AMIN PANEL:"
  echo "$AMIN_NODE_TOKEN"
else
  echo "Existing node token preserved. If the panel has not stored it, read it from $ENV_FILE locally."
fi
echo "Authenticated API: /api/v1/capabilities, /api/v1/system, /api/v1/inbounds"
echo "The agent is loopback-only; connect from the panel through a private tunnel or a verified HTTPS reverse proxy."
\\n'* && "$NODE_NAME" != *
[[ -f "$AMIN_XRAY_CONFIG" ]] || { echo "Xray config not found: $AMIN_XRAY_CONFIG (set AMIN_XRAY_CONFIG explicitly)." >&2; exit 1; }
[[ -x "$AMIN_XRAY_BINARY" ]] || { echo "Xray binary not executable: $AMIN_XRAY_BINARY (set AMIN_XRAY_BINARY explicitly)." >&2; exit 1; }
systemctl cat "$AMIN_XRAY_SERVICE" >/dev/null 2>&1 || { echo "Xray systemd unit not found: $AMIN_XRAY_SERVICE (set AMIN_XRAY_SERVICE explicitly)." >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
ASSET="amin-node-agent-linux-$ARCH"
curl -fL --retry 3 "https://github.com/$REPO/releases/latest/download/$ASSET" -o "$TMP/$ASSET"
curl -fL --retry 3 "https://github.com/$REPO/releases/latest/download/SHA256SUMS" -o "$TMP/SHA256SUMS"
EXPECTED="$(awk -v name="dist/$ASSET" '$2 == name {print $1}' "$TMP/SHA256SUMS")"
[[ "$EXPECTED" =~ ^[a-fA-F0-9]{64}$ ]] || { echo "Node-agent checksum is missing from release manifest." >&2; exit 1; }
printf '%s  %s\n' "$EXPECTED" "$TMP/$ASSET" | sha256sum -c -

install -d -o root -g root -m 0755 "$BIN_DIR"
install -d -o root -g root -m 0700 "$ENV_DIR"
install -o root -g root -m 0755 "$TMP/$ASSET" "$BIN_DIR/amin-node-agent"
umask 077
cat > "$ENV_FILE" <<EOF
AMIN_NODE_TOKEN=$AMIN_NODE_TOKEN
NODE_NAME=$NODE_NAME
AMIN_NODE_LISTEN=$AMIN_NODE_LISTEN
AMIN_XRAY_CONFIG=$AMIN_XRAY_CONFIG
AMIN_XRAY_BINARY=$AMIN_XRAY_BINARY
AMIN_XRAY_SERVICE=$AMIN_XRAY_SERVICE
EOF
chown root:root "$ENV_FILE"
chmod 0600 "$ENV_FILE"
install -o root -g root -m 0644 "$(dirname "$0")/systemd/amin-node-agent.service" "$UNIT_FILE"
systemctl daemon-reload
systemctl enable amin-node-agent.service
systemctl restart amin-node-agent.service
sleep 1
systemctl is-active --quiet amin-node-agent.service || { journalctl -u amin-node-agent.service -n 50 --no-pager >&2; exit 1; }
curl -fsS http://127.0.0.1:8787/health >/dev/null || { echo "Agent service is active but health check failed." >&2; exit 1; }

echo "AMIN Node Agent installed and listening on $AMIN_NODE_LISTEN."
if [[ "${NEW_TOKEN:-0}" == "1" ]]; then
  echo "Save this token now and enter it when registering this node in AMIN PANEL:"
  echo "$AMIN_NODE_TOKEN"
else
  echo "Existing node token preserved. If the panel has not stored it, read it from $ENV_FILE locally."
fi
echo "Authenticated API: /api/v1/capabilities, /api/v1/system, /api/v1/inbounds"
echo "The agent is loopback-only; connect from the panel through a private tunnel or a verified HTTPS reverse proxy."
\\r'* ]] || { echo "NODE_NAME must not contain line breaks." >&2; exit 1; }
[[ "$AMIN_XRAY_CONFIG" == /* && "$AMIN_XRAY_BINARY" == /* ]] || { echo "Xray paths must be absolute." >&2; exit 1; }
[[ "$AMIN_XRAY_SERVICE" =~ ^[a-zA-Z0-9_.@-]{1,128}$ ]] || { echo "Invalid AMIN_XRAY_SERVICE name." >&2; exit 1; }
[[ -f "$AMIN_XRAY_CONFIG" ]] || { echo "Xray config not found: $AMIN_XRAY_CONFIG (set AMIN_XRAY_CONFIG explicitly)." >&2; exit 1; }
[[ -x "$AMIN_XRAY_BINARY" ]] || { echo "Xray binary not executable: $AMIN_XRAY_BINARY (set AMIN_XRAY_BINARY explicitly)." >&2; exit 1; }
systemctl cat "$AMIN_XRAY_SERVICE" >/dev/null 2>&1 || { echo "Xray systemd unit not found: $AMIN_XRAY_SERVICE (set AMIN_XRAY_SERVICE explicitly)." >&2; exit 1; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
ASSET="amin-node-agent-linux-$ARCH"
curl -fL --retry 3 "https://github.com/$REPO/releases/latest/download/$ASSET" -o "$TMP/$ASSET"
curl -fL --retry 3 "https://github.com/$REPO/releases/latest/download/SHA256SUMS" -o "$TMP/SHA256SUMS"
EXPECTED="$(awk -v name="dist/$ASSET" '$2 == name {print $1}' "$TMP/SHA256SUMS")"
[[ "$EXPECTED" =~ ^[a-fA-F0-9]{64}$ ]] || { echo "Node-agent checksum is missing from release manifest." >&2; exit 1; }
printf '%s  %s\n' "$EXPECTED" "$TMP/$ASSET" | sha256sum -c -

install -d -o root -g root -m 0755 "$BIN_DIR"
install -d -o root -g root -m 0700 "$ENV_DIR"
install -o root -g root -m 0755 "$TMP/$ASSET" "$BIN_DIR/amin-node-agent"
umask 077
cat > "$ENV_FILE" <<EOF
AMIN_NODE_TOKEN=$AMIN_NODE_TOKEN
NODE_NAME=$NODE_NAME
AMIN_NODE_LISTEN=$AMIN_NODE_LISTEN
AMIN_XRAY_CONFIG=$AMIN_XRAY_CONFIG
AMIN_XRAY_BINARY=$AMIN_XRAY_BINARY
AMIN_XRAY_SERVICE=$AMIN_XRAY_SERVICE
EOF
chown root:root "$ENV_FILE"
chmod 0600 "$ENV_FILE"
install -o root -g root -m 0644 "$(dirname "$0")/systemd/amin-node-agent.service" "$UNIT_FILE"
systemctl daemon-reload
systemctl enable amin-node-agent.service
systemctl restart amin-node-agent.service
sleep 1
systemctl is-active --quiet amin-node-agent.service || { journalctl -u amin-node-agent.service -n 50 --no-pager >&2; exit 1; }
curl -fsS http://127.0.0.1:8787/health >/dev/null || { echo "Agent service is active but health check failed." >&2; exit 1; }

echo "AMIN Node Agent installed and listening on $AMIN_NODE_LISTEN."
if [[ "${NEW_TOKEN:-0}" == "1" ]]; then
  echo "Save this token now and enter it when registering this node in AMIN PANEL:"
  echo "$AMIN_NODE_TOKEN"
else
  echo "Existing node token preserved. If the panel has not stored it, read it from $ENV_FILE locally."
fi
echo "Authenticated API: /api/v1/capabilities, /api/v1/system, /api/v1/inbounds"
echo "The agent is loopback-only; connect from the panel through a private tunnel or a verified HTTPS reverse proxy."
