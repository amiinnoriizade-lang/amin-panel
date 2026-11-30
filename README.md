# AMIN PANEL

Independent VPN and server management platform.

**This repository is the product source.** It is not a renamed AminUI frontend and does not embed AminUI as its panel or control plane.

## Product direction

- Native Go backend and independently designed web UI.
- Dark RGB/neon visual language with electric/lightning accents, glass surfaces and readable customer pages.
- Inbounds are created by the administrator; customer accounts are created from a selected inbound.
- Multi-server management through authenticated, versioned node agents.
- Protocol-specific account models: username/password where applicable, keys/peers for WireGuard and AmneziaWG, secrets for MTProto, and tunnel endpoints for GRE.

## Protocol scope

PPTP, L2TP RAW, L2TP/IPsec, OpenVPN, OpenConnect, SSTP, IKEv2, WireGuard, AmneziaWG, GRE, MTProto Proxy and SSH.

A protocol is not considered production-ready merely because it appears in the UI. Each adapter must pass dependency checks, inbound lifecycle, account/peer provisioning and revocation, health reporting, traffic/expiry enforcement where supported, backup/rollback, and a real client connection test.

## Current status

The repository is being established as an independent Go application. The first implementation milestone is the native service/API foundation and CI. Protocol adapters are deliberately marked unavailable until their lifecycle and end-to-end tests exist; no fake success responses are returned.

## Development

Requires Go 1.24 or newer.

```sh
go test ./...
go run ./cmd/amin-panel
```

By default the service listens on `127.0.0.1:8090`. Set `AMIN_PANEL_ADDR` to change it.

## Security

Do not expose the development server directly to the internet. Production deployment must use TLS, secure secret storage, CSRF/origin protection, rate limiting, audited administrator actions, and a tested backup/restore procedure.

## License

See [LICENSE](LICENSE).
