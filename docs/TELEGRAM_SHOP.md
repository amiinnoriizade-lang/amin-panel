# Telegram Shop API

The Telegram shop is an authenticated integration API for the separately deployed AMIN sales bot. The bot never receives the panel administrator cookie or the VPN engine credentials.

## Configure the panel

The installer creates \`/etc/amin-panel/shop.env\` on first install and prints a one-time \`AMIN_TELEGRAM_SHOP_TOKEN\`. Keep that token private and copy it to the sales bot's environment.

Set the public HTTPS address in \`/etc/amin-panel/shop.env\`:

\`\`\`dotenv
AMIN_TELEGRAM_SHOP_TOKEN=<the-generated-64-character-token>
AMIN_PANEL_PUBLIC_URL=https://vpn.example.com
\`\`\`

Then restart the panel:

\`\`\`bash
systemctl restart amin-panel
\`\`\`

The public URL must be HTTPS and must reverse-proxy the panel, including the \`/sub/{token}\` subscription endpoint.

A standard-library Python adapter for the existing sales bot is included at [`telegram-shop/amin_panel_api.py`](../telegram-shop/amin_panel_api.py), with integration guidance in [`telegram-shop/README.md`](../telegram-shop/README.md).

Configure the bot with:

\`\`\`dotenv
AMIN_PANEL_API_URL=https://vpn.example.com
AMIN_PANEL_SHOP_TOKEN=<same-token>
\`\`\`

Every bot request must send \`X-AMIN-BOT-TOKEN\`. The token is compared in constant time. The bot token is independent of the Telegram Bot API token.

## Bot endpoints

- \`GET /api/v1/shop/bot/plans\` — list enabled plans.
- \`POST /api/v1/shop/bot/orders\` — create an order. JSON: \`telegramUserId\`, optional \`telegramUsername\`, \`planId\`, and \`clientName\`.
- \`POST /api/v1/shop/bot/orders/{id}/receipt\` — submit Telegram receipt \`fileId\`, \`telegramUserId\`, and optional \`caption\`. The order moves to \`awaiting_review\`.
- \`GET /api/v1/shop/bot/orders/{id}?telegramUserId=...\` — retrieve the caller's own order status and, after delivery, its subscription URL.

The bot should send \`X-AMIN-BOT-TOKEN: <token>\` and \`Content-Type: application/json\` for JSON requests. It must not expose the shop token to Telegram users.

## Admin workflow

1. Open AMIN PANEL and create a shop plan using \`POST /api/v1/shop/plans\`.
2. Select an existing inbound. The inbound protocol must match the plan protocol.
3. Set quota in bytes, duration in days, price in the smallest currency unit, and ISO-style currency code such as \`EUR\`.
4. The bot creates an order and accepts a receipt. Admins review \`GET /api/v1/shop/orders\`.
5. Approve with \`POST /api/v1/shop/orders/{id}/approve\` or reject with \`POST /api/v1/shop/orders/{id}/reject\`.

Approval provisions a client in the selected AminUI inbound, generates a per-client subscription token, and marks the order \`delivered\`. Provisioning is idempotent across retries: client credentials are persisted before the engine call and the existing client is checked before another is created.

Order states include \`awaiting_receipt\`, \`awaiting_review\`, \`provisioning\`, \`provisioning_failed\`, \`delivered\`, and \`rejected\`.

## Current boundaries

The current shop only accepts protocols for which AMIN PANEL can generate a per-client subscription link from live inbound/client settings: VLESS, VMess, Trojan, Shadowsocks, AnyTLS, TUIC and Hysteria. Other protocol families must not be offered as shop plans until their client configuration/export path has been implemented and tested.

Payments are currently manual receipt review. No bank/card gateway is integrated, and receipt file IDs are stored as metadata; the bot remains responsible for downloading/displaying the Telegram receipt to the admin. The panel does not claim that a receipt proves payment.
