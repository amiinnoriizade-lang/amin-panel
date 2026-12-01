"""Small standard-library client for the AMIN PANEL Telegram shop API."""
from __future__ import annotations

import json
import urllib.error
import urllib.parse
import urllib.request


class AminPanelShopAPI:
    def __init__(self, base_url: str, token: str, timeout: float = 15.0):
        self.base_url = base_url.rstrip("/")
        self.token = token
        self.timeout = timeout
        parsed = urllib.parse.urlparse(self.base_url)
        if parsed.scheme != "https" and parsed.hostname not in {"127.0.0.1", "::1", "localhost"}:
            raise ValueError("AMIN PANEL shop API requires HTTPS")
        if len(token) < 32:
            raise ValueError("shop API token must contain at least 32 characters")

    def _request(self, method: str, path: str, payload: dict | None = None) -> dict | list:
        body = None if payload is None else json.dumps(payload).encode("utf-8")
        request = urllib.request.Request(
            self.base_url + path,
            data=body,
            method=method,
            headers={
                "Accept": "application/json",
                "Content-Type": "application/json",
                "X-AMIN-BOT-TOKEN": self.token,
            },
        )
        try:
            with urllib.request.urlopen(request, timeout=self.timeout) as response:
                return json.loads(response.read().decode("utf-8"))
        except urllib.error.HTTPError as exc:
            try:
                detail = json.loads(exc.read().decode("utf-8"))
            except Exception:
                detail = {}
            raise RuntimeError(detail.get("error", f"AMIN PANEL returned HTTP {exc.code}")) from exc

    def list_plans(self) -> list[dict]:
        return self._request("GET", "/api/v1/shop/bot/plans")

    def create_order(self, telegram_user_id: int, plan_id: str, client_name: str,
                     telegram_username: str = "") -> dict:
        return self._request("POST", "/api/v1/shop/bot/orders", {
            "telegramUserId": int(telegram_user_id),
            "telegramUsername": telegram_username,
            "planId": plan_id,
            "clientName": client_name,
        })

    def submit_receipt(self, order_id: str, telegram_user_id: int, file_id: str,
                       caption: str = "") -> dict:
        return self._request("POST", f"/api/v1/shop/bot/orders/{urllib.parse.quote(order_id, safe='')}/receipt", {
            "telegramUserId": int(telegram_user_id),
            "fileId": file_id,
            "caption": caption,
        })

    def get_order(self, order_id: str, telegram_user_id: int) -> dict:
        query = urllib.parse.urlencode({"telegramUserId": int(telegram_user_id)})
        path = f"/api/v1/shop/bot/orders/{urllib.parse.quote(order_id, safe='')}?{query}"
        return self._request("GET", path)
