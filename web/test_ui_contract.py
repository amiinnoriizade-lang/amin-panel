#!/usr/bin/env python3
"""Static contract checks for the AMIN PANEL web shell."""
from html.parser import HTMLParser
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parent

class IDs(HTMLParser):
    def __init__(self):
        super().__init__()
        self.values = set()
    def handle_starttag(self, tag, attrs):
        value = dict(attrs).get("id")
        if value:
            self.values.add(value)

class DashboardContract(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.html = (ROOT / "index.html").read_text(encoding="utf-8")
        cls.js = (ROOT / "app.js").read_text(encoding="utf-8")
        cls.css = (ROOT / "style.css").read_text(encoding="utf-8")
        parser = IDs()
        parser.feed(cls.html)
        cls.ids = parser.values

    def test_all_static_js_id_lookups_exist(self):
        used = set(re.findall(r'\$\(["\']([A-Za-z0-9_-]+)["\']\)', self.js))
        self.assertFalse(used - self.ids, f"Missing HTML IDs: {sorted(used - self.ids)}")

    def test_reference_artwork_is_bundled_locally(self):
        self.assertTrue((ROOT / "amin-operator.svg").is_file())
        self.assertTrue((ROOT / "world-map.svg").is_file())
        self.assertIn('src="/amin-operator.svg"', self.html)
        self.assertIn('src="/world-map.svg"', self.html)

    def test_subscription_views_are_present(self):
        for value in ("subscriptions", "subscription-view", "public-subscription",
                      "public-sub-content", "subscription-list"):
            self.assertIn(value, self.html + self.js)

    def test_external_city_photo_is_attributed_and_scripts_are_local(self):
        self.assertNotRegex(self.html, r'<script[^>]+src="https?://')
        self.assertIn("upload.wikimedia.org/wikipedia/commons/6/6b/Magere_Brug_in_Amsterdam.jpg", self.html)
        self.assertIn("Heinz-Josef Lücking", self.html)
        self.assertIn("CC BY-SA 3.0", self.html)

if __name__ == "__main__":
    unittest.main()
