# Delivery gates

The product target includes PPTP, L2TP RAW, L2TP/IPsec, OpenVPN, OpenConnect, SSTP, IKEv2, WireGuard, AmneziaWG, GRE, MTProto Proxy and SSH.

## Foundation — in progress
- [x] Independent repository and native Go HTTP service
- [x] Versioned health and capability endpoints
- [x] Independent RGB/neon responsive dashboard shell
- [x] Unit tests and GitHub Actions build/test workflow
- [x] Hardened localhost-only systemd unit and local package installer
- [ ] Authentication, session lifecycle, password reset and MFA
- [ ] Persistent database, migrations, audit log and backup/restore

## Control plane
- [x] Node metadata registration and restricted read-only agent health probe (private HTTP or public HTTPS)\n- [ ] Secure node enrollment with one-time credentials, mutual authentication and protected secret storage
- [ ] Agent heartbeat, version negotiation, retry/idempotency and remote command orchestration
- [x] Xray/AminUI-backed inbound list/create/delete through authenticated engine API
- [x] Client list/create/update/delete from a selected inbound with protocol-aware identities and quota/expiry fields
- [x] Client quota/expiry/enable fields and Xray online/last-seen lookup surfaced in the panel (protocol coverage still requires E2E verification)\n- [x] Five-second client traffic polling with calculated upload/download rates from AminUI counters\n- [ ] Membership-level online state and production-verified traffic refresh for every protocol
- [ ] Role-based access and audit trail

## Protocol adapter acceptance
Every adapter must implement dependency/capability checks, install/check, configure, start, stop, status, remove, inbound lifecycle, account/peer provisioning and revocation. Then it must pass a real client connection test and quota/expiry enforcement where supported. Protocols must not be reported as available until these gates pass.

| Protocol | Adapter status |
|---|---|
| PPTP | Engine API wired; install/E2E acceptance pending |
| L2TP RAW | Engine API mapping wired; install/E2E acceptance pending |
| L2TP/IPsec | Engine API mapping wired; install/E2E acceptance pending |
| OpenVPN | Engine API wired; install/E2E acceptance pending |
| OpenConnect | Engine API wired; install/E2E acceptance pending |
| SSTP | Engine API wired; install/E2E acceptance pending |
| IKEv2 | Engine API wired; install/E2E acceptance pending |
| WireGuard | Engine API wired; install/E2E acceptance pending |
| AmneziaWG | Engine API alias wired; install/E2E acceptance pending |
| GRE | Engine API wired; install/E2E acceptance pending |
| MTProto Proxy | Engine API wired; install/E2E acceptance pending |
| SSH | Engine API wired; install/E2E acceptance pending |

## Release hardening
- [ ] HTTPS deployment, CSRF/origin policy and rate limiting
- [ ] Secrets rotation and secure node key storage
- [ ] Clean Ubuntu install, upgrade, rollback and restore drills
- [ ] End-to-end tests for every supported protocol
- [ ] Signed versioned release packages for amd64 and arm64

A UI label, stub route or successful compile is not evidence that a protocol is implemented.
