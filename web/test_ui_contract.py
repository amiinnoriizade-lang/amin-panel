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

    def test_no_external_script_or_image_dependency(self):
        self.assertNotRegex(self.html, r'<script[^>]+src="https?://')
        self.assertNotRegex(self.html, r'<img[^>]+src="https?://')

if __name__ == "__main__":
    unittest.main()
