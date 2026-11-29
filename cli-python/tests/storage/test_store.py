from __future__ import annotations

from pathlib import Path

from factories import (
    FAKE_VERSION,
    OUTDATED_VERSION,
    make_ad,
    make_match,
)

from jobranger.storage.store import (
    Store,
)

MAX_ATTEMPTS = 3


def test_should_refresh_stale_assessments_without_losing_ads(tmp_path: Path) -> None:
    store = Store(tmp_path / "ads.db")
    stale = make_ad(
        label="junior",
        description="Build Java services.",
        match=make_match(version=OUTDATED_VERSION),
    )
    fresh = make_ad(
        id="finn:2", source_id="2", label="open", description="Build software."
    )
    store.upsert_ad(stale)
    store.upsert_ad(fresh)
    for _ in range(3):
        store.bump_label_attempts([stale.id])
    store.set_state("nav_position", "cursor-one")

    refreshed = store.refresh_assessments(FAKE_VERSION)

    pending = store.pending_classification(MAX_ATTEMPTS)
    assert refreshed is True
    assert [ad.id for ad in pending] == [stale.id]
    assert pending[0].description == stale.description
    assert pending[0].match is None
    assert store.cursors()["nav_position"] == "cursor-one"
    assert len(store.active_ads()) == 2


AT = "2026-10-09T10:00:00+00:00"
LATER = "2026-10-10T10:00:00+00:00"


def _store_with_ad(tmp_path: Path, **overrides: object) -> tuple[Store, str]:
    store = Store(tmp_path / "ads.db")
    ad = make_ad(**overrides)
    store.upsert_ad(ad)
    return store, ad.id


def test_should_soft_delete_application_when_applied_is_unmarked(
    tmp_path: Path,
) -> None:
    store, ad_id = _store_with_ad(tmp_path)
    store.mark_ad(ad_id, "applied", AT)

    store.unmark_ad(ad_id, "applied", LATER)

    [application] = store.applications(include_removed=True)
    assert (store.applications(), application.removed_at, len(application.events)) == (
        [],
        LATER,
        1,
    )


def test_should_create_database_readable_by_owner_only(tmp_path: Path) -> None:
    path = tmp_path / "data" / "jobranger" / "ads.db"

    Store(path)

    assert (path.stat().st_mode & 0o777, path.parent.stat().st_mode & 0o777) == (
        0o600,
        0o700,
    )
