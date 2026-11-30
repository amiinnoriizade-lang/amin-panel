# Real VPN engine integration

## Pinned implementation

- Repository: `https://github.com/amiinnoriizade-lang/amin-vpn-ui`
- Commit: `de0919d5716198b28268e2c82fee3d8b85db0040`
- Submodule path: `engine/amin-vpn-engine`

The pinned source contains protocol services and the inbound/account lifecycle. The source tree, not the dashboard protocol list, is authoritative for capabilities.

## Implemented panel-to-engine API bridge

The panel's authenticated engine client uses AminUI's own session cookie and XMLHttpRequest header, then validates the engine's JSON success envelope. The following panel routes call the real engine API:

- `GET /api/v1/engine/inbounds` — list real inbounds.
- `POST /api/v1/engine/inbounds` — create an inbound through AminUI's inbound API.
- `PATCH /api/v1/engine/inbounds/{id}` — update an inbound's name, enable state, listen address, port, protocol settings and transport/TLS configuration. Protocol changes are rejected in-place; delete and recreate to change protocol.\n- `DELETE /api/v1/engine/inbounds/{id}` — delete an inbound.
- `GET /api/v1/engine/clients` — list inbound clients, online email matches and last-online timestamps.
- `POST /api/v1/engine/clients` — add clients to a real inbound.
- `PATCH /api/v1/engine/clients/{inboundID}/{clientID}` — update a client.
- `DELETE /api/v1/engine/clients/{inboundID}/{clientID}` — delete a client.

The inbound editor preloads verified minimal defaults for VLESS, VMess, Trojan, Shadowsocks, AnyTLS, TUIC and Hysteria 2; transport/TLS/Reality settings remain operator-configurable JSON. Non-Xray protocol defaults are filled by AminUI's own server-side normalizer.\n\nThe client page samples engine traffic counters every five seconds and estimates upload/download rates from deltas. This is not packet-level telemetry, and AminUI's online/last-online APIs are email-based rather than a verified per-protocol membership session feed.

Configure the panel service in the root-managed, service-readable file `/etc/amin-panel/engine.env` (created empty by the installer), then restart `amin-panel.service` with systemd. The file is not overwritten on upgrades. Set these values:

- `AMIN_ENGINE_BASE_URL` — engine base URL including its configured base path (for example `http://127.0.0.1:2053/panel`).
- `AMIN_ENGINE_USERNAME`
- `AMIN_ENGINE_PASSWORD`

The engine's built-in panel API is appended beneath that base path. The release bundle now includes the pinned AminUI executable. The installer initializes its private database, randomizes the engine's administrator credentials, binds the internal web listener to `127.0.0.1`, and writes this URL and credentials into `/etc/amin-panel/engine.env`. The `amin-panel-engine.service` unit runs the engine as root because its VPN daemons manage host networking. The AMIN PANEL control plane runs as the dedicated unprivileged `amin-panel` user. Plain HTTP is accepted only for loopback engine connections. If the engine is not configured, panel engine routes return `503`; they do not create pretend active inbounds or clients.

## Node agent scope

Node records can be registered as metadata and checked through a read-only `/health` endpoint. Plain HTTP is restricted to private or loopback IPs; public agent endpoints require HTTPS with certificate validation. This probe does not enroll or authenticate an agent, issue bearer credentials, run commands, configure remote daemons, or synchronize remote inbounds. A node marked online only means its unauthenticated health endpoint responded successfully.

## Deployment boundary and remaining work

The AMIN PANEL web service runs unprivileged; the bundled AminUI engine has its own root-owned systemd service. The installer backs up the panel binary, engine binary, web assets and both units before replacement. The engine database and logs are isolated under `/var/lib/amin-panel/engine` and `/var/log/amin-panel/engine`.

Before production, implement a root-owned, narrow engine service/socket; securely provision engine credentials; add authenticated node enrollment and heartbeat; bind panel objects to engine objects; add protocol-specific configuration validation; and pass real connection, accounting, quota, expiry, revocation, clean-install, upgrade and rollback tests.

## Build the engine (release workflow)

```sh
git submodule update --init --recursive
cd engine/amin-vpn-engine
go version
```

The dedicated GitHub Actions workflow uses Go 1.26.2, builds the pinned engine and nested daemons, verifies the executable version, and publishes a SHA-256 checksum. It is manually dispatched to avoid expensive duplicate builds on every panel change. The tag-triggered release workflow compiles the panel and engine and assembles them into one installable archive. The manual engine workflow remains available for engine-only verification.

The panel API build is not a replacement for `amin-vpn-engine`.
