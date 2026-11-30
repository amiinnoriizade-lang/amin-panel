# Third-party source notices

## AMIN VPN engine

- Source repository: https://github.com/amiinnoriizade-lang/amin-vpn-ui
- Pinned source commit: `de0919d5716198b28268e2c82fee3d8b85db0040`
- Imported as Git submodule: `engine/amin-vpn-engine`
- Upstream module path: `github.com/mhsanaei/3x-ui/v2`
- License: GNU General Public License version 3 (GPL-3.0); see [LICENSE](LICENSE).

The source project contains real protocol lifecycle code for PPTP, L2TP, OpenVPN, OpenConnect, SSTP, IKEv2, WireGuard C, AmneziaWG, GRE, MTProto and SSH, plus Xray-native protocol support. It also contains daemon/process supervision, RADIUS/accounting, routing, database models and end-to-end tests.

AMIN PANEL is a separate product repository. The engine is pinned as a source dependency so changes can be reviewed and integrated without silently copying or rewriting upstream implementation. Modified engine code must retain applicable copyright and license notices and be distributed under GPL-3.0 terms.

## Current integration boundary

The submodule is source-pinned and buildable as a separate engine component. The AMIN PANEL control-plane APIs do not yet orchestrate its inbound/client lifecycle. Until the integration adapter, permission boundary and end-to-end tests are completed, the AMIN PANEL dashboard must not claim that VPN inbounds or clients are operational.
