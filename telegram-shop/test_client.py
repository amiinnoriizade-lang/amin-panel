import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse, parse_qs

from amin_panel_api import AminPanelShopAPI


class Handler(BaseHTTPRequestHandler):
    seen = []

    def log_message(self, *_):
        pass

    def _send(self, payload):
        raw = json.dumps(payload).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        self.__class__.seen.append((self.command, self.path, self.headers.get("X-AMIN-BOT-TOKEN"), None))
        if self.path == "/api/v1/shop/bot/plans":
            return self._send([{"id": "plan-1", "name": "1GB"}])
        if self.path.startswith("/api/v1/shop/bot/orders/"):
            return self._send({"orderId": "order-1", "status": "delivered", "subscriptionUrl": "https://panel.example/sub/token"})
        self.send_error(404)

    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        payload = json.loads(raw or b"{}")
        self.__class__.seen.append((self.command, self.path, self.headers.get("X-AMIN-BOT-TOKEN"), payload))
        if self.path == "/api/v1/shop/bot/orders":
            return self._send({"orderId": "order-1", "status": "awaiting_receipt"})
        if self.path == "/api/v1/shop/bot/orders/order-1/receipt":
            return self._send({"status": "awaiting_review"})
        self.send_error(404)


class ShopClientTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        Handler.seen = []
        cls.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()
        cls.api = AminPanelShopAPI(f"http://127.0.0.1:{cls.server.server_port}", "x" * 64)

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.thread.join(timeout=2)
        cls.server.server_close()

    def test_plans_orders_receipts_and_user_scoped_status(self):
        self.assertEqual(self.api.list_plans()[0]["id"], "plan-1")
        order = self.api.create_order(123, "plan-1", "Buyer", "buyer")
        self.assertEqual(order["orderId"], "order-1")
        receipt = self.api.submit_receipt("order-1", 123, "telegram-file-id", "paid")
        self.assertEqual(receipt["status"], "awaiting_review")
        status = self.api.get_order("order-1", 123)
        self.assertEqual(status["status"], "delivered")
        self.assertEqual(len(Handler.seen), 4)
        for _, _, token, _ in Handler.seen:
            self.assertEqual(token, "x" * 64)
        self.assertEqual(Handler.seen[1][3]["telegramUserId"], 123)
        self.assertEqual(parse_qs(urlparse(Handler.seen[3][1]).query)["telegramUserId"], ["123"])

    def test_rejects_plain_http_for_public_hosts(self):
        with self.assertRaises(ValueError):
            AminPanelShopAPI("http://panel.example.com", "x" * 64)


if __name__ == "__main__":
    unittest.main()
