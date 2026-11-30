# Real VPN engine integration

## Pinned implementation

The actual protocol implementation is pinned at:

- Repository: `https://github.com/amiinnoriizade-lang/amin-vpn-ui`
- Commit: `de0919d5716198b28268e2c82fee3d8b85db0040`
- Submodule path: `engine/amin-vpn-engine`

This is not a mock protocol list. The source includes:

| Capability | Source implementation |
|---|---|
| PPTP | `web/service/pptp.go` |
| L2TP / IPsec | `web/service/l2tp.go`, `web/service/ipsec_bundle.go`, `web/service/charon.go` |
| OpenVPN | `web/service/openvpn.go` |
| OpenConnect | `web/service/openconnect.go` |
| SSTP | `web/service/sstp.go` |
| IKEv2 | `web/service/ikev2.go` |
| WireGuard | `web/service/wgc.go` (where present in the pinned source) |
| AmneziaWG | `web/service/awg.go`, `web/service/amneziawg_dkms.go` |
| GRE | `web/service/gre.go`, `web/service/greipsec.go` |
| MTProto | `web/service/mtproto.go` |
| SSH | `web/service/ssh.go`, `web/service/ssh_server.go` |
| Shared daemon supervision | `web/service/procmgr.go` |
| Authentication/accounting | `web/service/radius.go`, `web/service/radius_eap.go` |
| Inbound/client lifecycle | `web/service/inbound.go`, `web/service/account.go`, `web/controller/inbound.go`, `web/controller/clients.go` |

The exact source tree is authoritative; filenames and behavior must be checked against the pinned commit before wiring an adapter.

## Architecture decision

Keep the AMIN PANEL identity, Persian neon-electric UI, login, and independent public API. Run the protocol engine behind a privileged local boundary, not as arbitrary shell commands from HTTP handlers. The panel service must authenticate and authorize every request; the engine boundary must validate typed requests, restrict protocol operations, and return observed daemon state rather than optimistic success.

The integration sequence is:

1. Build and test the pinned engine in CI.
2. Define a typed local engine API for inbound create/update/delete, client create/update/delete, status, traffic and online sessions.
3. Add a root-owned engine service/socket with a narrow allow-list; keep the web panel unprivileged.
4. Implement a database-backed mapping between AMIN PANEL IDs and engine inbound/client IDs.
5. Wire the UI forms to the real engine lifecycle and only mark an object active after the engine confirms it.
6. Add protocol-specific E2E tests using the source project's test harness and Ubuntu 24.04.
7. Package the panel, engine, required daemon assets and installer with checksums and rollback.

## Build locally

Initialize the pinned engine submodule:

```sh
git submodule update --init --recursive
cd engine/amin-vpn-engine
go version
go build -o ../../dist/amin-vpn-engine .
```

The upstream source currently declares Go 1.26.2. The release builder must use that toolchain and preserve its own pinned submodules/assets. Do not treat the small AMIN PANEL API binary as a replacement for the VPN engine.

## Operational status

This branch wires the exact source dependency and builds it separately. It does **not** yet connect AMIN PANEL's node, inbound or client API to the engine. No production installer should be issued until that control boundary and real protocol E2E tests are complete.
