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
- [x] Isolated administrator/reseller session roles and default-deny access to administrator APIs for reseller sessions
- [ ] Fine-grained permission matrix and audit trail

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
## Product features — implementation and remaining acceptance

These are explicit release blockers. Existing AminUI source is a reference implementation, not evidence that the feature has been ported into this repository.

### Live subscriptions
- [x] Store engine-linked subscription tokens against a stable inbound/client identity (legacy static tokens remain supported for compatibility).
- [x] Re-check live client enabled/deleted/expiry state and regenerate supported Xray subscription links from current inbound/client settings on every request.
- [x] Return live status, expiry and observed upload/download usage in subscription management APIs.
- [x] Revoke subscription tokens and stop serving links when the linked engine client is disabled or deleted.
- [x] Add a customer-facing subscription page with QR code, copyable subscription/config, live usage, quota, protocol and expiry; retain the raw import endpoint at `/sub/{token}`.
- [x] Test disabled/deleted clients, reseller-owned token creation/revocation, live engine lookup and customer-facing subscription page rendering.
- [ ] Add changed-credential/quota/expiry regeneration, missing-engine behavior and cross-client isolation test coverage for all supported protocols.

### Resellers and delegated permissions
- [x] Add reseller profiles, hashed credentials, ownership records and a byte-based quota ledger with create/top-up/deduct/delete quote rules.
- [x] Enforce traffic allowance, forced days-per-GB, minimum create/top-up, allowed inbound IDs and ownership on reseller client create/edit/delete and subscription operations.
- [ ] Add per-reseller client-count limits, robust lifetime traffic reconciliation across engine counter resets and bulk-operation limits.
- [x] Add admin reseller CRUD, enable/disable, recharge/debit, inbound assignment, isolated reseller dashboard and scoped API routes.
- [ ] Add immutable audit events for balance changes, ownership transfer and admin actions.
- [x] Test reseller login isolation from administrator APIs, assigned-inbound validation, client creation/top-up/delete and unused-quota refund.
- [ ] Add adversarial multi-reseller cross-ownership tests and concurrency tests proving aggregate limits cannot be bypassed by parallel requests, reset or bulk operations.

### Telegram shop
- [x] Implement shop plan catalog, order lifecycle, unique order IDs and duplicate pending-order protection.
- [x] Implement Telegram receipt metadata submission and admin approve/reject/retry workflow.
- [ ] Add immutable payment audit trail and real payment-provider integration; receipt metadata alone is not proof of payment.
- [x] On admin approval, persist client credentials, check for an existing engine client, provision idempotently and create a live subscription token.
- [ ] Verify Telegram bot polling/delivery and automatic recovery from process crashes during provisioning.
- [x] Link Telegram user ID, order, engine client identity and subscription token; support receipt retries and provisioning-failure retry.
- [ ] Add reseller attribution, duplicate webhook/replay tests, refund handling and crash-recovery lease tests.
- [x] Test bot-token auth, Telegram-user order ownership, receipt submission, idempotent provisioning and live subscription delivery with a mocked VPN engine.
- [ ] Add Telegram Bot API integration tests and payment-provider tests; never mark an order paid based only on a client callback.

### UI and release acceptance
- [x] Add real navigation/pages for reseller management, reseller workspace and Telegram shop plan/order review.
- [x] Add AminUI-backed creation forms for the full native/Xray protocol catalogue, protocol-specific client identity modes, OpenVPN/OpenConnect/SSTP/IKEv2 certificate generation, and Xray WireGuard key generation.
- [ ] Visually verify dashboard and every management page against the approved AMIN reference at desktop and mobile breakpoints, including the saved cyber character, map/country card and live visual effects.
- [ ] Build a clean-install/upgrade test matrix for supported Ubuntu versions and amd64/arm64; verify backup and rollback.
- [ ] Publish a release only after protocol E2E, subscription, reseller, shop, security and UI acceptance suites pass.

**Release rule:** implemented API/UI milestones are not a production release. The remaining checkboxes, clean install/upgrade, security review, screenshot QA and protocol E2E gates must pass before publishing a stable installer. A green compile/CI run is necessary but not sufficient.
