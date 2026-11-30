# AMIN Remote Node Agent

The standalone AMIN PANEL release includes a separate Linux AMD64 Agent executable for remote Xray nodes. It is built from the same pinned AminUI source revision as the bundled engine; it does not require Sanaei or another VPN panel.

## Install on a remote Xray server

1. Extract the AMIN PANEL release archive on the panel host.
2. Copy the complete `remote-node/` directory to the remote Xray host.
3. On the remote host, verify Xray is already installed and its default config exists at `/usr/local/etc/xray/config.json`, with binary `/usr/local/bin/xray` and systemd unit `xray.service`.
4. Run `sudo bash install-node-agent.sh` from the copied directory.

The installer generates a 256-bit random bearer token, stores it in root-only `/etc/amin-node-agent/agent.env` (mode 0600), installs `amin-node-agent.service`, and starts the Agent. It prints the token once so the administrator can register the node in AMIN PANEL. Existing Agent credentials are preserved during reinstall.

The Agent defaults to `127.0.0.1:8787`. This is intentional: do not expose the unencrypted Agent HTTP listener directly to the public Internet.

## Connect the panel to the Agent

Use one of these network arrangements:

- **SSH tunnel:** keep the Agent on remote loopback and create a persistent SSH local-forward from the AMIN PANEL host to the remote node's `127.0.0.1:8787`. Register the panel-side tunnel address and forwarded port (for example `127.0.0.1:18787`) in the node form. Keep the SSH key restricted and the tunnel supervised.
- **Private network:** set `AMIN_NODE_LISTEN` to the node's private interface address and `AMIN_NODE_ALLOW_PUBLIC=yes` before first install, restrict TCP/8787 with the host firewall to the AMIN PANEL host/private subnet, and register that private address with HTTP. The variable name is inherited from the Agent and is required for any non-loopback bind; it does not make public plaintext exposure safe.
- **TLS reverse proxy:** keep the Agent on loopback, terminate HTTPS with a valid certificate in a reverse proxy, proxy all `/health` and `/api/v1/` paths to `127.0.0.1:8787`, and register the proxy's public IP and HTTPS port in AMIN PANEL. Restrict the proxy with firewall rules to the panel host where possible.

In AMIN PANEL, open **Nodes → Add node**, enter the display name and node IP, Agent endpoint address/port, select HTTPS only when using a valid TLS endpoint, and paste the printed token. The token is encrypted at rest by the panel and is never returned by the node API.

## Supported remote operations

The current Agent controls Xray-backed VLESS, VMess, Trojan and Shadowsocks inbounds. It can list/create/delete inbounds and create/delete basic clients. Each mutation validates the staged Xray configuration with the installed Xray binary before replacing the config, keeps a timestamped backup, and restarts Xray with rollback on restart failure.

Remote client update, per-user quota/expiry, traffic accounting, subscription links/QR generation, automatic enrollment/token rotation and persistent heartbeats are not implemented yet. Do not treat Agent health status as proof that a VPN client can connect. Run a real connection test after creating each inbound.

## Security notes

- The Agent requires a bearer token of at least 32 characters and uses constant-time token comparison.
- `/health` is public and read-only; every `/api/v1/*` endpoint requires bearer authentication.
- The Agent's HTTP listener must stay on loopback, a trusted private network, or behind a TLS reverse proxy.
- Keep the Agent token private. To rotate it, update `AMIN_NODE_TOKEN` in `/etc/amin-node-agent/agent.env`, restart `amin-node-agent.service`, and update the token in AMIN PANEL. Re-enrollment/rotation UI is not yet automated.
