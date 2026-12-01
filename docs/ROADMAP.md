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
## Product features — not yet implemented in AMIN PANEL

These are explicit release blockers. Existing AminUI source is a reference implementation, not evidence that the feature has been ported into this repository.

### Live subscriptions
- [ ] Replace stored static subscription content with a server-side renderer tied to a stable engine client identity (node, inbound, client ID/email).
- [ ] Generate the subscription response from current enabled state, quota, expiry and current inbound/client configuration on every request (with bounded caching only if invalidation is guaranteed).
- [ ] Revoke by disabling/deleting the subscription-to-client mapping and prevent revoked tokens from returning configuration.
- [ ] Add subscription detail page with readable status, quota/usage/expiry, copy link, QR code and client update instructions.
- [ ] Add tests for changed credentials, changed quota/expiry, disabled/deleted clients, missing engine, token revocation and cross-client isolation.

### Resellers and delegated permissions
- [ ] Port the AminUI reseller profile, balance ledger and ownership model; do not copy only the UI.
- [ ] Enforce per-reseller client count, traffic allowance, expiry, minimum create/top-up, allowed inbound IDs and account ownership on every API mutation.
- [ ] Add admin CRUD, recharge/debit, audit events and reseller dashboard/API routes.
- [ ] Add adversarial tests proving a reseller cannot access another reseller's clients or unassigned inbounds and cannot bypass limits through edit, reset, delete or bulk operations.

### Telegram shop
- [ ] Implement shop catalog/plans, order lifecycle and unique order references.
- [ ] Implement payment-provider integration or manual receipt submission with immutable audit trail and admin approve/reject actions.
- [ ] On approved payment, provision the selected engine client atomically/idempotently and deliver the actual live subscription/config to the Telegram account.
- [ ] Link Telegram identity, panel client, reseller attribution and order; handle duplicate webhooks, retries, refunds and provisioning failures.
- [ ] Add tests using a mocked Telegram API and payment provider; never mark an order paid based only on a client callback.

### UI and release acceptance
- [ ] Add real navigation and pages for resellers and Telegram shop; hide unavailable actions rather than rendering nonfunctional controls.
- [ ] Visually verify dashboard and every management page against the approved AMIN reference at desktop and mobile breakpoints.
- [ ] Build a clean-install/upgrade test matrix for supported Ubuntu versions and amd64/arm64; verify backup and rollback.
- [ ] Publish a release only after protocol E2E, subscription, reseller, shop, security and UI acceptance suites pass.

**Release rule:** until the checkboxes above are implemented and their tests pass, AMIN PANEL must not be described or packaged as having live subscriptions, reseller management, or a Telegram shop. A green compile/CI run is necessary but not sufficient.
