# AMIN PANEL

Independent VPN and server management platform with a Persian RTL neon-electric administration interface.

This is a separate native Go application. AminUI is integrated as the actual VPN engine; its panel is not embedded as the AMIN PANEL control plane.

## Implemented in this development branch

- Native Go HTTP service, first-run administrator setup, PBKDF2-HMAC-SHA256 password hashing and expiring server-side sessions.
- Per-source throttling after eight failed administrator logins within a five-minute window.
- Persistent JSON state with detached snapshots, private file permissions and atomic replacement.
- Persian RTL neon/electric dashboard.
- Authenticated AminUI engine API bridge for real inbound list/create/update/delete and client list/create/update/delete.
- Protocol-aware client identity mapping and structured credential, enable, quota, expiry, IP-limit and comment fields.
- AminUI online-client and last-online lookups, plus five-second traffic-counter sampling with estimated upload/download rates.
- Node metadata registration, restricted read-only agent health probes and safe node metadata deletion (private/loopback HTTP or HTTPS).
- CI coverage for Go tests, frontend syntax, installer shell syntax and native panel build.

## Still incomplete — not production-ready

- Secure node enrollment/pairing, bearer-token provisioning/storage, authenticated agent commands, heartbeats and remote node orchestration.
- Installer-managed VPN engine installation/configuration/supervision. The engine is built as a separate CI artifact; the panel installer does not install or supervise it yet.
- Per-membership online status and per-protocol end-to-end tunnel verification. Speed is an estimate from sampled counters, not packet-level telemetry.
- Full create/connect/traffic/quota/expiry/revoke acceptance for every protocol.
- MFA, role-based access, audit log, automated backups/restore, signed release packages and full upgrade/rollback drills.

The branch `integration/real-vpn-engine` pins `amiinnoriizade-lang/amin-vpn-ui` at `de0919d5716198b28268e2c82fee3d8b85db0040`. The current CI workflow tests the panel; the separate manually dispatched engine workflow builds the pinned VPN engine. A successful build is not proof of a working VPN tunnel. Do not use this development build to sell or serve customer VPN accounts.

## Development

Requires Go 1.24 or newer for the panel API.

```sh
go test ./...
go run ./cmd/amin-panel
```

By default the service listens on `127.0.0.1:8090`. Set `AMIN_PANEL_ADDR` to change it. State is stored at `/var/lib/amin-panel/state.json`; set `AMIN_PANEL_DATA` for local development.

Open the panel over HTTPS. On first visit, create the initial administrator account. Passwords must be at least 12 characters. The session cookie is Secure and is not sent over plain HTTP.

## Installation status

A hardened localhost-only systemd unit and backup-aware installer are included. A production release package is not yet available; the engine lifecycle, remote-node control plane and end-to-end protocol acceptance gates must pass first.

## License

GNU GPL-3.0-or-later. See [LICENSE](LICENSE).
