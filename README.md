# AMIN PANEL

Independent VPN and server management platform with a Persian RTL neon-electric administration interface with a dynamically versioned, live host telemetry dashboard.

This is a standalone product: its own Go control plane, web interface, installer, systemd services, data directories and a pinned, bundled AminUI VPN engine. The AminUI management API is private on loopback; customers and operators use the AMIN PANEL interface. No pre-existing VPN panel is required.

## Implemented in this development branch

- Native Go HTTP service, first-run administrator setup, PBKDF2-HMAC-SHA256 password hashing and expiring server-side sessions.
- Per-source throttling after eight failed administrator logins within a five-minute window.
- Persistent JSON state with detached snapshots, private file permissions and atomic replacement.
- Persian RTL neon/electric dashboard.
- Authenticated AminUI engine API bridge for real inbound list/create/update/delete and client list/create/update/delete.
- Protocol-aware client identity mapping and structured credential, enable, quota, expiry, IP-limit and comment fields.
- AminUI-backed inbound creation catalogue for Xray (VLESS, VMess, Trojan, Shadowsocks, AnyTLS, TUIC, Hysteria 1/2, Naive and Xray WireGuard) plus native L2TP/IPsec, L2TP RAW, PPTP, OpenVPN, OpenConnect, SSTP, IKEv2, kernel WireGuard, AmneziaWG, GRE, MTProto and SSH. The panel generates OpenVPN/OpenConnect/SSTP/IKEv2 certificates and valid X25519 keys for Xray WireGuard; real external connection tests and host-firewall automation remain release gates. See [protocol support matrix](docs/PROTOCOL_SUPPORT.md).
- AminUI online-client and last-online lookups, plus five-second traffic-counter sampling with estimated upload/download rates.
- Engine-linked per-client subscription tokens: public links re-check live client existence, enable state and expiry, regenerate supported protocol links from current inbound/client settings, and expose live usage/expiry in the manager.
- Reseller accounts with isolated login roles, admin-managed inbound assignments and balance limits, scoped client list/create/edit/delete, byte-based quota ledger, top-ups and unused-quota refunds. Reseller-owned subscriptions can be issued and revoked independently.
- Telegram shop API with a private bot token, plan catalogue, Telegram-user-bound orders and receipt submission, admin review UI, idempotent client provisioning and per-order subscription delivery for the supported Xray protocol set. See [Telegram Shop API setup](docs/TELEGRAM_SHOP.md) and the [existing Python sales-bot adapter](telegram-shop/README.md).
- Remote node registration with encrypted-at-rest bearer credentials (AES-256-GCM and a separate 0600 key), authenticated native Agent API calls, capabilities/system inspection, inbound list/create/delete, and supported client create/delete. Public Agent endpoints require HTTPS; plaintext HTTP is restricted to private/loopback IPs, and redirects are blocked.
- Node health probes, node metadata deletion with inbound-reference protection, and Persian UI flows for remote node and user management.
- CI coverage for Go tests (including encrypted credential vault and authenticated Agent API flows), frontend syntax, installer shell syntax, systemd unit validation and native panel build.

## Still incomplete — not production-ready

- Automated node-agent installation, secure pairing/enrollment and token rotation, persistent heartbeats and remote synchronization/orchestration. Current registration requires a compatible Agent already installed and its token entered by an administrator.
- First clean-install and upgrade acceptance on supported Ubuntu/Debian hosts, including the bundled engine's daemon provisioning and protocol-by-protocol connectivity checks.
- Per-membership online status and per-protocol end-to-end tunnel verification. Speed is an estimate from sampled counters, not packet-level telemetry.
- Full create/connect/traffic/quota/expiry/revoke acceptance for every protocol; the reseller usage ledger currently accumulates observed traffic snapshots and still needs an engine-provided lifetime counter to guarantee reconciliation across an admin counter reset.
- Deployment and end-to-end integration of the separate Telegram sales-bot repository; the panel API and management UI are present, but the bot must be configured with the generated shop token and its receipt-forwarding/polling workflow must be verified.
- Shop plan export for non-Xray protocols (L2TP/IPsec, OpenVPN, OpenConnect, SSTP, IKEv2, WireGuard/AmneziaWG), real payment gateway integration, and receipt image retrieval inside the panel.
- Full screenshot-based visual acceptance against the saved RGB reference on desktop/mobile, MFA, audit log, automated backups/restore, signed release packages and full upgrade/rollback drills.

The branch `integration/real-vpn-engine` pins `amiinnoriizade-lang/amin-vpn-ui` at `de0919d5716198b28268e2c82fee3d8b85db0040`. Tagged releases and integration-branch test builds are assembled as one archive containing the panel, bundled VPN engine and remote node Agent executables, their systemd units, the web assets and installers. The archive includes a separate remote-node/ directory with the Agent install script and secure connection guide. The installer provisions the engine database with random credentials, binds its management listener to `127.0.0.1`, and configures the AMIN PANEL service to use it. A successful build is not proof of a working VPN tunnel; this branch still requires clean-install and protocol E2E acceptance before a stable release.

## Development

Requires Go 1.24 or newer for the panel API.

```sh
go test ./...
go run ./cmd/amin-panel
```

By default the service listens on `127.0.0.1:8090`. Set `AMIN_PANEL_ADDR` to change it. State is stored at `/var/lib/amin-panel/state.json`; set `AMIN_PANEL_DATA` for local development.

Open the panel over HTTPS. On first visit, create the initial administrator account. Passwords must be at least 12 characters. The session cookie is Secure and is not sent over plain HTTP.

## Live host dashboard configuration

The authenticated `GET /api/v1/system/metrics` endpoint reads CPU usage, memory, root-filesystem usage, uptime, kernel/OS, CPU count and network-interface byte counters from the panel host. Rates are calculated from successive samples; the first sample is a baseline.

The server city/country and flag are intentionally not guessed. To show the correct location and provider, add these optional values to `/etc/amin-panel/engine.env` and restart `amin-panel.service`:

```sh
AMIN_PANEL_LOCATION_CITY=Amsterdam
AMIN_PANEL_LOCATION_COUNTRY=Netherlands
AMIN_PANEL_LOCATION_CODE=NL
AMIN_PANEL_PUBLIC_IP=203.0.113.10
AMIN_PANEL_PROVIDER=Example-Hosting
```

Replace the example values with the actual server details. These settings are display metadata only; they do not change the network bind address.

## Standalone installation

After a release is published, install the complete panel and bundled VPN engine on a supported Ubuntu/Debian host with:

```sh
curl -fsSL https://raw.githubusercontent.com/amiinnoriizade-lang/amin-panel/integration/real-vpn-engine/install.sh | sudo bash
```

The installer downloads one version-matched release bundle, installs the panel and engine as separate systemd services, creates isolated data/log directories, generates private engine credentials, binds the engine's own management web listener to loopback, and keeps a backup before replacing an existing installation. The same archive contains remote-node/amin-node-agent and its own install script for separate deployment on Xray nodes. No AminUI/VPN-UI/Sanaei panel installation is needed. The engine runs as root because its VPN daemons manage interfaces, routes and firewall rules; the AMIN PANEL web service runs unprivileged.

The installer URL above is available from the development branch, but the release asset is not considered ready for customer deployment until the clean-install/upgrade and protocol E2E gates below pass.

## License

GNU GPL-3.0-or-later. See [LICENSE](LICENSE).


## Dashboard sharing and live map (preview branch)

The RGB command-center preview includes locally generated QR codes, clipboard fallback, per-client subscription URLs with revocation, and server/node map markers based on public-IP geolocation. Subscription URLs are bearer links: anyone holding a URL can retrieve that client's encoded configuration, so revoke links that are no longer needed. Private node IPs are not geolocated. Connection URI generation currently covers VLESS, VMess, Trojan, Shadowsocks, AnyTLS, Hysteria2 and TUIC when the relevant inbound settings are available; profile-based protocols still require dedicated export support.
