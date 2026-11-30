# AMIN PANEL

Independent VPN and server management platform with a Persian RTL neon-electric administration interface.

This is a standalone product: its own Go control plane, web interface, installer, systemd services, data directories and a pinned, bundled AminUI VPN engine. The AminUI management API is private on loopback; customers and operators use the AMIN PANEL interface. No pre-existing VPN panel is required.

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
- First clean-install and upgrade acceptance on supported Ubuntu/Debian hosts, including the bundled engine's daemon provisioning and protocol-by-protocol connectivity checks.
- Per-membership online status and per-protocol end-to-end tunnel verification. Speed is an estimate from sampled counters, not packet-level telemetry.
- Full create/connect/traffic/quota/expiry/revoke acceptance for every protocol.
- MFA, role-based access, audit log, automated backups/restore, signed release packages and full upgrade/rollback drills.

The branch `integration/real-vpn-engine` pins `amiinnoriizade-lang/amin-vpn-ui` at `de0919d5716198b28268e2c82fee3d8b85db0040`. Tagged releases are assembled as one archive containing both executables, both systemd units, the web assets and the installer. The installer provisions the engine database with random credentials, binds its management listener to `127.0.0.1`, and configures the AMIN PANEL service to use it. A successful build is not proof of a working VPN tunnel; this branch still requires clean-install and protocol E2E acceptance before a stable release.

## Development

Requires Go 1.24 or newer for the panel API.

```sh
go test ./...
go run ./cmd/amin-panel
```

By default the service listens on `127.0.0.1:8090`. Set `AMIN_PANEL_ADDR` to change it. State is stored at `/var/lib/amin-panel/state.json`; set `AMIN_PANEL_DATA` for local development.

Open the panel over HTTPS. On first visit, create the initial administrator account. Passwords must be at least 12 characters. The session cookie is Secure and is not sent over plain HTTP.

## Standalone installation

After a release is published, install the complete panel and bundled VPN engine on a supported Ubuntu/Debian host with:

```sh
curl -fsSL https://raw.githubusercontent.com/amiinnoriizade-lang/amin-panel/integration/real-vpn-engine/install.sh | sudo bash
```

The installer downloads one version-matched release bundle, installs the panel and engine as separate systemd services, creates isolated data/log directories, generates private engine credentials, binds the engine's own management web listener to loopback, and keeps a backup before replacing an existing installation. No AminUI/VPN-UI/Sanaei panel installation is needed. The engine runs as root because its VPN daemons manage interfaces, routes and firewall rules; the AMIN PANEL web service runs unprivileged.

The installer URL above is available from the development branch, but the release asset is not considered ready for customer deployment until the clean-install/upgrade and protocol E2E gates below pass.

## License

GNU GPL-3.0-or-later. See [LICENSE](LICENSE).
