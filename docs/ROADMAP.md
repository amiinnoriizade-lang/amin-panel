# Delivery gates

The product target includes PPTP, L2TP RAW, L2TP/IPsec, OpenVPN, OpenConnect, SSTP, IKEv2, WireGuard, AmneziaWG, GRE, MTProto Proxy and SSH, plus the Xray protocols supported by the pinned engine.

## Foundation — in progress
- [x] Independent repository and native Go HTTP service
- [x] Versioned health endpoint
- [x] Persian RTL neon responsive dashboard
- [x] CI for Go tests, JavaScript syntax, installer syntax and panel build
- [x] Localhost-only systemd unit and backup-aware panel installer
- [x] Initial administrator setup, password hashing and expiring sessions
- [x] Failed-login throttling
- [x] Persistent JSON state with detached snapshots and atomic private writes
- [ ] MFA, password reset and session revocation UI
- [ ] Database migrations, audit log and automated backup/restore

## Control plane
- [x] Node metadata registration and restricted read-only agent health probe
- [ ] Secure node enrollment, one-time credentials, mutual authentication and protected secret storage
- [ ] Agent heartbeat, version negotiation, retry/idempotency and remote command orchestration
- [x] AminUI-backed real inbound list/create/update/delete through authenticated engine API
- [x] Real client list/create/update/delete with protocol-aware identities
- [x] Structured client credentials, enable, quota, expiry and IP-limit fields
- [x] Online-email/last-online lookup and five-second traffic-counter sampling
- [ ] Verified per-membership online state and production-verified speed refresh across protocols
- [ ] Database-backed mapping between AMIN PANEL IDs and engine IDs
- [ ] Role-based access and audit trail

## Protocol acceptance

Every protocol must pass dependency checks, install/configure/start/stop/status/remove, inbound lifecycle, account/peer provisioning and revocation. Then it must pass a real client connection test and quota/expiry enforcement where supported. Protocols must not be reported as production-ready until these gates pass.

| Protocol family | Current state |
|---|---|
| PPTP, L2TP, OpenVPN, OpenConnect, SSTP, IKEv2 | Engine API bridge exists; installation and client E2E pending |
| WireGuard, AmneziaWG, GRE, MTProto, SSH | Engine API mapping exists; installation and client E2E pending |
| VLESS, VMess, Trojan, Shadowsocks, AnyTLS, TUIC, Naive, Hysteria | Engine API mapping exists; protocol-specific configuration and client E2E pending |

## Release hardening
- [ ] Installer-managed engine installation and supervision behind a privileged local boundary
- [ ] HTTPS deployment, origin/CSRF policy review and API rate limiting
- [ ] Engine/node secret rotation and secure storage
- [ ] Clean Ubuntu install, upgrade, rollback and restore drills
- [ ] End-to-end tests for every supported protocol
- [ ] Signed versioned release packages for amd64 and arm64

A UI label, protocol allowlist, successful API call or successful compile is not evidence that a protocol is operational.
