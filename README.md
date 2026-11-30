# AMIN PANEL

Independent VPN and server management platform with a Persian RTL neon-electric administration interface.

This is a separate repository and a native Go application. It does not embed AminUI as its panel or control plane.

## Implemented in the current development build

- Native Go HTTP service and health endpoint.
- First-run administrator setup and password login.
- PBKDF2-HMAC-SHA256 password hashing and server-side expiring sessions.
- Persistent JSON state with atomic file replacement.
- Authenticated node metadata registration and inbound metadata definitions.
- Responsive Persian RTL dashboard with neon/electric visual styling.
- CI tests for authentication, setup-once behavior, protected API routes and native build.
- systemd unit and local installer skeleton.

## Not implemented yet

The following are product targets, **not operational features in this build**:

- Node agent enrollment, mutual authentication, heartbeats or remote command execution.
- Actual VPN daemon installation, configuration or lifecycle management.
- Client provisioning, revocation, online status, live speed or traffic accounting.
- Working adapters for PPTP, L2TP RAW, L2TP/IPsec, OpenVPN, OpenConnect, SSTP, IKEv2, WireGuard, AmneziaWG, GRE, MTProto Proxy and SSH.
- Production-grade rate limiting, MFA, audit logging, backup/restore and upgrade rollback.

The current inbound form stores a definition only; it does not start a VPN service. The UI intentionally labels all protocols as awaiting real adapters. Do not use this build to sell or serve customer VPN accounts.

## Development

Requires Go 1.24 or newer.

```sh
go test ./...
go run ./cmd/amin-panel
```

By default the service listens on `127.0.0.1:8090`. Set `AMIN_PANEL_ADDR` to change it. State is stored at `/var/lib/amin-panel/state.json`; set `AMIN_PANEL_DATA` for local development.

Open the panel over HTTPS. On first visit, create the initial administrator account. Passwords must be at least 12 characters. The session cookie is Secure and will not be sent over plain HTTP.

## Installation status

A hardened systemd unit and installer skeleton are included. A release package is not yet declared production-ready; the operational protocol adapters and security hardening listed above must pass tests first.

## License

GNU GPL-3.0-or-later. See [LICENSE](LICENSE).
