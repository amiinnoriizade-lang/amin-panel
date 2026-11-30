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
- [ ] Node enrollment with one-time credentials and mutual authentication
- [ ] Heartbeat, health, version negotiation, retry and idempotency
- [ ] Inbound CRUD initiated from AMIN PANEL
- [ ] Client CRUD from a selected inbound, including protocol-native identity models
- [ ] Quota, expiry, enable/disable, online state and live traffic
- [ ] Role-based access and audit trail

## Protocol adapter acceptance
Every adapter must implement dependency/capability checks, install/check, configure, start, stop, status, remove, inbound lifecycle, account/peer provisioning and revocation. Then it must pass a real client connection test and quota/expiry enforcement where supported. Protocols must not be reported as available until these gates pass.

| Protocol | Adapter status |
|---|---|
| PPTP | Not implemented |
| L2TP RAW | Not implemented |
| L2TP/IPsec | Not implemented |
| OpenVPN | Not implemented |
| OpenConnect | Not implemented |
| SSTP | Not implemented |
| IKEv2 | Not implemented |
| WireGuard | Not implemented |
| AmneziaWG | Not implemented |
| GRE | Not implemented |
| MTProto Proxy | Not implemented |
| SSH | Not implemented |

## Release hardening
- [ ] HTTPS deployment, CSRF/origin policy and rate limiting
- [ ] Secrets rotation and secure node key storage
- [ ] Clean Ubuntu install, upgrade, rollback and restore drills
- [ ] End-to-end tests for every supported protocol
- [ ] Signed versioned release packages for amd64 and arm64

A UI label, stub route or successful compile is not evidence that a protocol is implemented.
