#!/usr/bin/env python3
"""Structural regression checks for the approved AMIN RGB dashboard composition."""
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
html = (ROOT / "web/index.html").read_text(encoding="utf-8")
css = (ROOT / "web/style.css").read_text(encoding="utf-8")
app = (ROOT / "web/app.js").read_text(encoding="utf-8")

required_html = (
    'lang="fa" dir="rtl"',
    'class="sidebar"',
    'class="hero-copy"',
    'class="hero-character"',
    'class="hero-location"',
    'id="country-landmark"',
    'class="map-art world-map"',
    'id="world-routes"',
    'id="world-nodes"',
    'id="recent-connections"',
    'id="cpu-value"',
    'id="ram-value"',
    'id="disk-value"',
    'id="online-count"',
)
missing = [item for item in required_html if item not in html]
if missing:
    raise SystemExit("Dashboard reference elements missing: " + ", ".join(missing))

for asset in ("amin-hero.svg", "amin-mark.svg", "qrcode.min.js"):
    if not (ROOT / "web" / ("assets/" + asset if asset.endswith(".svg") else asset)).is_file():
        raise SystemExit("Dashboard asset missing: " + asset)

desktop_start = css.rfind("@media(min-width:901px)")
desktop_end = css.find("@media(max-width:900px)", desktop_start)
if desktop_start < 0 or desktop_end < 0:
    raise SystemExit("Desktop reference layout media block missing")
desktop = css[desktop_start:desktop_end]
for selector in (
    ".hero-character{grid-column:1;grid-row:1}",
    ".hero-copy{grid-column:2;grid-row:1}",
    ".hero-location{grid-column:3;grid-row:1}",
):
    if selector not in desktop:
        raise SystemExit("Desktop hero placement regression: " + selector)

mobile_hero_marker = css.rfind(".hero-copy{grid-column:1/-1;grid-row:1}")
mobile_start = css.rfind("@media(max-width:620px)", 0, mobile_hero_marker)
mobile = css[mobile_start:mobile_hero_marker + 300] if mobile_start >= 0 else ""
for selector in (
    ".hero-copy{grid-column:1/-1;grid-row:1}",
    ".hero-character{grid-column:1;grid-row:2;min-height:164px}",
    ".hero-location{grid-column:2;grid-row:2;padding:10px}",
):
    if selector not in mobile:
        raise SystemExit("Mobile hero placement regression: " + selector)

for feature in ("function updateSystemMetrics", "function refreshWorldMap", "function renderRecentConnections"):
    if feature not in app:
        raise SystemExit("Live dashboard behavior missing: " + feature)



# The sign-in, subscription workspace and mobile navigation are part of the
# approved customer-facing experience, not just the dashboard hero.
required_html += (
    'id="auth-form"',
    'class="auth-card"',
    'data-page="subscriptions"',
    'data-page="shop"',
    'data-page="protocols"',
    'id="view"',
)
missing = [item for item in required_html if item not in html]
if missing:
    raise SystemExit("Customer-facing UI elements missing: " + ", ".join(missing))

for selector in (
    ".subscription-hero{",
    ".subscription-card{",
    ".subscription-status{",
    ".subscription-link code{",
    ".auth-card{",
    ".auth-card input:focus",
    ".sidebar .nav{",
    ".app{padding-bottom:calc(68px + env(safe-area-inset-bottom))}",
):
    if selector not in css:
        raise SystemExit("Visual styling regression: " + selector)

if "var(--amin-purple)" in css:
    raise SystemExit("Undefined AMIN color token remains: --amin-purple")
if "var(--amin-violet)" not in css:
    raise SystemExit("AMIN violet token is not used by navigation accents")
if "@media(prefers-reduced-motion:reduce)" not in css:
    raise SystemExit("Reduced-motion accessibility styling missing")

print("AMIN RGB visual acceptance passed: dashboard, login, subscriptions, mobile navigation, accessibility and local assets.")
