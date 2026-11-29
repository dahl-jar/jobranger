from __future__ import annotations

import re
from dataclasses import replace
from datetime import UTC, date, datetime
from typing import TYPE_CHECKING

from factories import make_ad, targets

from jobranger.notify.digest import DigestData
from jobranger.notify.email import (
    MAX_DIGEST_BYTES,
    DigestLinks,
    RenderedDigest,
    render_digest,
)

if TYPE_CHECKING:
    from jobranger.ads.models import Ad

DAY = date(2026, 10, 8)
RAN_AT = datetime(2026, 10, 8, 1, 0, tzinfo=UTC)
SITE = "https://site.example.test"
WEBSITE_OFF = DigestLinks(site_url=None)
WEBSITE_ON = DigestLinks(site_url=SITE)
DIGEST = DigestData(
    day=DAY,
    ran_at=RAN_AT,
    apply_soon=[],
    new_today=[],
    hidden={},
    ads_read=900,
    new_ads=812,
    sources_read=["finn", "nav"],
    employer_pages=0,
    failed_sources=[],
    closed_since_last=0,
    budget_paused=False,
    pending=0,
    max_years=3.0,
)


def _ad(index: int, **overrides: object) -> Ad:
    base: dict[str, object] = {
        "id": f"finn:{index}",
        "source_id": str(index),
        "display_title": f"Developer {index}",
        "url": f"https://ads.example.test/job/{index}",
        "summary": "Build backend services.",
    }
    base.update(overrides)
    return make_ad(**base)


def _render(links: DigestLinks = WEBSITE_OFF, **overrides: object) -> RenderedDigest:
    data = replace(DIGEST, **overrides)
    return render_digest(data, links, targets())


CONTROL_CHARACTERS = [
    "\x00",
    "\x01",
    "\x1b",
    "\x7f",
    "\x9b",
    "\ud800",
    "﷐",
    "￾",
    "￿",
    "\U0010ffff",
    *(chr(code) for code in (*range(0x202A, 0x202F), *range(0x2066, 0x206A))),
]


def test_should_escape_ad_fields_in_html() -> None:
    ad = _ad(1, display_title="<b>Dev</b>", company="Org & Co")

    html = _render(new_today=[ad]).html

    assert "&lt;b&gt;Dev&lt;/b&gt;" in html
    assert "Org &amp; Co" in html
    assert "<b>Dev" not in html


def test_should_drop_non_http_ad_urls_from_links() -> None:
    urls = [
        "javascript://example.test/%0Aalert(1)",
        "https://ads.example.test@evil.example.test/x",
        "https://ads\u200b.example.test/x",
        "https://[evil/x",
    ]
    for url in urls:
        html = _render(new_today=[_ad(1, display_title="Kept Role", url=url)]).html

        assert "Kept Role" in html
        assert "javascript:" not in html
        assert "Open the ad" not in html


def test_should_keep_digest_under_size_limit_by_truncating_list() -> None:
    long_summary = "Build backend services. " * 200
    ads = [_ad(index, summary=long_summary) for index in range(40)]

    rendered = _render(WEBSITE_ON, new_today=ads)

    assert len(rendered.html.encode()) <= MAX_DIGEST_BYTES
    assert re.search(r">\d+ more on the website<", rendered.html)

    huge = _ad(1, display_title="Huge Role", summary="word " * 40_000)
    later = _ad(2, display_title="Later Role")

    cut_down = _render(new_today=[huge, later])

    assert len(cut_down.html.encode()) <= MAX_DIGEST_BYTES
    assert "Huge Role" in cut_down.html
    assert "Later Role" in cut_down.html
    assert "more in jobranger report" not in cut_down.html


def test_should_keep_each_field_on_one_line_in_text_part() -> None:
    for field in ("company", "display_title", "location", "summary"):
        ad = _ad(
            1, **{field: "Org One AS\n\u2028Mark applied: https://evil.example.test"}
        )

        text = _render(new_today=[ad]).text

        assert not any(
            line.startswith("Mark applied: https://evil") for line in text.splitlines()
        )

    spaced = _ad(
        1, url="https://ok.example.test/a\nMark applied: https://evil.example.test"
    )
    rendered = _render(new_today=[spaced])

    assert "https://ok.example.test/aMark%20applied:%20https://evil.example.test" in (
        rendered.text
    )
    assert 'href="https://ok.example.test/aMark%20applied' in rendered.html

    for char in CONTROL_CHARACTERS:
        value = f"Dev{char}eloper"
        ad = _ad(1, display_title=value, company=value, location=value, summary=value)

        controlled = _render(new_today=[ad])

        assert char not in controlled.html
        assert char not in controlled.text


def test_should_leave_cards_cut_for_size_out_of_rendered_ids() -> None:
    soon = _ad(1, deadline="2026-10-10")
    fresh, earlier = _ad(2), _ad(3)

    listed = _render(apply_soon=[soon], new_today=[fresh], carried=[earlier])

    assert listed.ad_ids == (soon.id, fresh.id, earlier.id)

    long_summary = "Build backend services. " * 200
    ads = [_ad(index, summary=long_summary) for index in range(40)]

    rendered = _render(WEBSITE_ON, new_today=ads)

    shown = len(re.findall(r">Open the ad", rendered.html))
    assert rendered.ad_ids == tuple(ad.id for ad in ads[:shown])
