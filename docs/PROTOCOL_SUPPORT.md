# Protocol support and acceptance status

AMIN PANEL uses the pinned AminUI engine source (\`de0919d5716198b28268e2c82fee3d8b85db0040\`) for native VPN service management. The engine source includes protocol-specific settings defaults and validation; the panel does not claim that a protocol is production-ready merely because it appears in the catalogue.

## Inbound creation paths

| Protocol | Engine path | Panel creation support | Special handling |
|---|---|---|---|
| VLESS | Xray | Yes | TCP, WS, gRPC, TLS and Reality fields |
| VMess | Xray | Yes | TCP, WS, gRPC and TLS |
| Trojan | Xray | Yes | Password identity, transport and TLS |
| Shadowsocks | Xray | Yes | Cipher and password |
| AnyTLS | Xray | Yes | Password identity |
| TUIC | Xray | Yes | UUID plus password |
| Hysteria 1 / 2 | Xray | Yes | Version 1 and version 2 settings kept distinct |
| Naive | Xray/AminUI | Yes, advanced settings | Password identity; review TLS settings before production |
| WireGuard (Xray) | Xray | Yes | X25519 server keypair is generated and validated by the panel |
| L2TP/IPsec | AminUI native service | Yes | IPsec PSK generation; UDP 500/4500/1701 |
| L2TP RAW | AminUI native service | Yes | Explicitly disables IPsec and enables raw L2TP |
| PPTP | AminUI native service | Yes | Username/password; TCP 1723 and GRE |
| OpenVPN | AminUI native service | Yes | Server certificate/key generation |
| OpenConnect | ocserv | Yes | Certificate/key generation |
| SSTP | AminUI native service | Yes | Certificate/key generation |
| IKEv2/IPsec | strongSwan | Yes | Certificate/CA generation; EAP-MSCHAPv2 or PSK |
| WireGuard (kernel) | AminUI native service | Yes | AminUI generates per-server/per-client keys |
| AmneziaWG | AminUI native service | Yes | AminUI generates keys; obfuscation parameters are exposed in advanced settings |
| GRE | AminUI native service | Yes | GRE/FOU and optional IPsec settings |
| MTProto Proxy | AminUI native service | Yes | Classic, secure and TLS modes |
| SSH Tunnel | AminUI native service | Yes | Username/password accounts |

The panel normalizes the protocol aliases expected by the pinned AminUI engine: \`l2tp-raw\` is sent as \`l2tp\` with \`allowRaw=true\`; \`amneziawg\` is sent as \`awg\`; and \`hysteria2\` is sent as \`hysteria\` with \`version=2\`.

## Client identity handling

The client editor now uses protocol-appropriate identity fields:
- UUID plus password for TUIC.
- Password for Trojan, AnyTLS, Naive, OpenVPN, OpenConnect, SSTP, IKEv2, L2TP and PPTP.
- Authentication secret for Hysteria.
- Username plus password for SSH.
- Email/ID identity for Shadowsocks, WireGuard, AmneziaWG, GRE and MTProto.

The engine API validates protocol names before sending inbound requests. WireGuard (Xray) receives a valid X25519 private/public keypair if one was not supplied; a mismatched supplied public key is rejected.

## Certificates

The panel exposes authenticated certificate-generation endpoints backed by the pinned AminUI controller:
- OpenVPN: \`generate-openvpn-certs\`
- OpenConnect: \`generate-ocserv-cert\`
- SSTP: \`generate-sstp-cert\`
- IKEv2: \`generate-ikev2-cert\`

The generated certificates are self-signed. Production deployments should use a trusted certificate where the protocol and client support it, and distribute the CA certificate securely.

## Release gates still required

The creation forms and API mappings are implemented, but this is not the same as a successful connection from a clean server. Before calling every protocol production-ready, run a clean-install matrix that verifies:

1. The release artifact contains and extracts every required daemon/helper from the pinned AminUI engine build.
2. The daemon starts, creates an inbound, provisions a client and deletes the client/inbound.
3. Firewall rules allow the chosen custom inbound ports and protocol-specific fixed ports.
4. A real external client connects, authenticates, transfers traffic and respects quota/expiry.
5. Upgrade and rollback preserve service data and certificates.

The installer does not silently rewrite UFW/firewalld policy for arbitrary custom ports. Administrators must allow the selected inbound ports and fixed protocol ports in their host firewall. PPTP is obsolete and insecure; use it only when compatibility requires it.
