# AMIN PANEL

Independent VPN and server management platform with a Persian RTL neon-electric administration interface.

This is a separate repository and a native Go application. It does not embed AminUI as its panel or control plane.

## Implemented in the current development branch

- Native Go HTTP service, health endpoint, first-run administrator setup and password login.
- PBKDF2-HMAC-SHA256 password hashing and server-side expiring sessions.
- Persistent JSON state with atomic file replacement.
- Persian RTL neon/electric dashboard.
- Authenticated bridge to the pinned AminUI engine for real inbound list/create/delete.
- Protected client list/create/update/delete operations through the engine API.
- Protocol-aware client identity mapping and structured client fields for credentials, enable state, quota, expiry, IP limit and comment.
- AminUI online-client and last-online lookups, plus five-second traffic polling with estimated upload/download rates from engine counters.
- CI tests for Go packages, frontend JavaScript syntax and native panel build.
- GitHub Actions build of the pinned VPN engine for Ubuntu amd64.

## Still incomplete — do not treat as production-ready

- Nodes can be registered and checked through a read-only agent `/health` probe (private HTTP, or public HTTPS with certificate validation). Secure enrollment/pairing, bearer-token storage, heartbeats and remote-node command execution are not implemented.
- Automatic installation, configuration and lifecycle supervision of the engine from the AMIN PANEL installer.
- Per-membership online status and per-protocol E2E validation. Current speed is an estimate based on sampled counters, not packet-level telemetry.
- Full end-to-end create/connect/traffic/revoke verification for every protocol and for remote nodes.
- Production hardening such as rate limiting, MFA, audit logging, backup/restore and upgrade rollback.

The branch `integration/real-vpn-engine` pins the source from `amiinnoriizade-lang/amin-vpn-ui` at `de0919d5716198b28268e2c82fee3d8b85db0040`. The current GitHub Actions engine artifact is built from that pinned source. Engine API calls are real and return errors when the engine is unavailable; a successful CI build is not proof of a working VPN tunnel. Do not use this development build to sell or serve customer VPN accounts.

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
