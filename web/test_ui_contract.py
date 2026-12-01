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

    def test_server_location_comes_from_server_public_ip(self):
        self.assertIn('mux.Handle("/api/v1/server/location"', (ROOT.parent / "internal/httpapi/server.go").read_text(encoding="utf-8"))
        self.assertIn('https://ipwho.is/', (ROOT.parent / "internal/httpapi/location.go").read_text(encoding="utf-8"))
        self.assertIn('optional("/api/v1/server/location")', self.js)
        self.assertIn('countryFlag(d.countryCode)', self.js)
        self.assertIn('id="server-ip"', self.html)
        self.assertIn('id="server-isp"', self.html)
        self.assertIn('$("server-isp").textContent=d.isp||"—"', self.js)
        self.assertIn("موقعیت سرور اصلی", self.html)
        self.assertNotIn('countryCode","countryCode"', self.js)
        self.assertNotIn("Amsterdam", self.html + self.js)
        self.assertIn("isAllowedLandmarkImageURL", (ROOT.parent / "internal/httpapi/location.go").read_text(encoding="utf-8"))
        self.assertIn('id="location-landmark"', self.html)

    def test_reference_visual_treatment_is_present(self):
        for token in ("@keyframes bolt-flicker", ".hero:after", ".operator-halo",
                      ".map-pin", "@media(prefers-reduced-motion:reduce)",
                      "linear-gradient(145deg,#17243bdf"):
            self.assertIn(token, self.css)
        self.assertIn('class="hero-operator"', self.html)
        self.assertIn('class="dashboard-grid"', self.html)
        self.assertIn('id="dashboard-protocols"', self.html)
        self.assertIn('id="management-head"', self.html)
        self.assertIn('id="location-landmark"', self.html)
        self.assertIn("landmarkImageUrl", self.js)

    def test_node_form_does_not_require_manual_geolocation(self):
        self.assertNotIn('field("کشور محل سرور","country")', self.js)
        self.assertNotIn('field("کد کشور دوحرفی', self.js)
        self.assertIn('field("آدرس IP نود","address")', self.js)

if __name__ == "__main__":
    unittest.main()
