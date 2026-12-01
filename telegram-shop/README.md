# Existing Telegram sales bot adapter

Use \`amin_panel_api.py\` from the existing Python sales bot. This is a client adapter, not a second Telegram bot and not a replacement for the existing receipt-forwarding handlers.

Configure the existing bot service:

\`\`\`dotenv
AMIN_PANEL_API_URL=https://vpn.example.com
AMIN_PANEL_SHOP_TOKEN=<the-token-from-/etc/amin-panel/shop.env>
\`\`\`

Example:

\`\`\`python
import os
from amin_panel_api import AminPanelShopAPI

shop = AminPanelShopAPI(
    os.environ["AMIN_PANEL_API_URL"],
    os.environ["AMIN_PANEL_SHOP_TOKEN"],
)

# Show enabled plans to the Telegram user.
plans = shop.list_plans()

# After the user selects a plan.
order = shop.create_order(
    telegram_user_id=message.from_user.id,
    telegram_username=message.from_user.username or "",
    plan_id=selected_plan["id"],
    client_name=chosen_client_name,
)

# After the user sends a receipt photo/document.
receipt = shop.submit_receipt(
    order_id=order["orderId"],
    telegram_user_id=message.from_user.id,
    file_id=message.photo[-1].file_id,
    caption=message.caption or "",
)

# Forward/download the receipt in the existing admin review chat as before.
# After an admin approves it, poll the order status and send the returned URL.
status = shop.get_order(order["orderId"], message.from_user.id)
if status["status"] == "delivered":
    await message.reply_text("اشتراک شما آماده است:\n" + status["subscriptionUrl"])
    # Optional: also send status["subscriptionPageUrl"] for QR and quota/expiry details.
\`\`\`

The API stores Telegram file IDs and requires the same Telegram user ID for receipt submission and order lookup. The existing bot must continue forwarding the actual receipt to the admin for visual review. After approval, poll \`get_order\` (for example every 10–20 seconds for a short period) and send \`subscriptionUrl\` to the buyer. \`subscriptionPageUrl\` opens the QR/usage/expiry page.

Do not put the shop token in source control, Telegram messages, logs or callback data. The helper uses only Python's standard library and validates HTTPS for non-loopback hosts.
