from __future__ import annotations

import fcntl
import os
from typing import TYPE_CHECKING

import httpx
import pytest
from factories import (
    FIXTURES,
    FakeProvider,
    ListSink,
    make_ad,
    make_assessment,
    make_match,
    targets,
)

from jobranger import paths, pipeline
from jobranger.events import CancelToken, RunEvent, RunMode
from jobranger.matching.guidance import DEFAULT_TEXT
from jobranger.matching.profile import load_profile
from jobranger.matching.prompt import assessment_version, build_system
from jobranger.matching.rules import limit_rules
from jobranger.pipeline import RunResult, run_pass
from jobranger.settings import (
    AppConfig,
    ProfileRef,
    SourcesConfig,
)
from jobranger.sources.base import (
    Source,
    SourceBatch,
)
from jobranger.storage.store import Store

if TYPE_CHECKING:
    from collections.abc import Callable, Iterator
    from pathlib import Path

    from jobranger.ads.models import Ad
    from jobranger.sources.base import FetchContext

NO_SOURCES = SourcesConfig(nav=False, employers=False, finn=False, linkedin=False)
CONFIG = AppConfig(
    profile=ProfileRef(path=FIXTURES / "profile_user.yaml"),
    targets=targets(),
    sources=NO_SOURCES,
)
DEFAULT_SYSTEM = build_system(
    DEFAULT_TEXT,
    limit_rules(CONFIG.targets.limits),
    load_profile(FIXTURES / "profile_user.yaml"),
)
VERSION = assessment_version(DEFAULT_SYSTEM)


@pytest.fixture(autouse=True)
def state_dir(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> Path:
    path = tmp_path / "state"
    monkeypatch.setenv("JOBRANGER_STATE_DIR", str(path))
    return path


@pytest.fixture(autouse=True)
def config_dir(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("JOBRANGER_CONFIG_DIR", str(tmp_path / "config"))


def _offline_client() -> httpx.Client:
    return httpx.Client(
        transport=httpx.MockTransport(lambda request: httpx.Response(404))
    )


def _run(store: Store, config: AppConfig = CONFIG, **overrides: object) -> RunResult:
    options: dict[str, object] = {
        "events": ListSink(),
        "cancel": CancelToken(),
        "provider": FakeProvider(),
        "http": _offline_client(),
        "mode": RunMode.manual,
        **overrides,
    }
    return run_pass(
        config,
        store,
        options["events"],
        options["cancel"],
        mode=options["mode"],
        provider=options["provider"],
        http=options["http"],
    )


def _new_ad(index: int, **overrides: object) -> Ad:
    base: dict[str, object] = {
        "id": f"fake:{index}",
        "source": "fake",
        "source_id": str(index),
        "title": f"Utvikler {index}",
        "company": f"Org {index} AS",
        "url": f"https://jobs.example.test/{index}",
        "description": "Build Java services.",
        "match": None,
        "is_programming_job": None,
        "display_title": None,
        "role_type": None,
        "published": None,
    }
    base.update(overrides)
    return make_ad(**base)


def _source(
    name: str, ads: list[Ad], before: Callable[[], None] | None = None
) -> Source:
    def fetch(ctx: FetchContext) -> SourceBatch:
        if before is not None:
            before()
        return SourceBatch(source=name, ads=tuple(ads), read=len(ads))

    return Source(name, fetch)


def _use_sources(monkeypatch: pytest.MonkeyPatch, sources: list[Source]) -> None:
    monkeypatch.setattr(pipeline, "enabled_sources", lambda config: sources)


def _use_two_new_ads(monkeypatch: pytest.MonkeyPatch) -> None:
    _use_sources(monkeypatch, [_source("fake", [_new_ad(1), _new_ad(2)])])


def _seed_reusable_pair(
    store: Store, monkeypatch: pytest.MonkeyPatch, **classified: object
) -> Ad:
    store.upsert_ad(
        make_ad(
            id="finn:1",
            title="Backend Developer",
            label="junior",
            description="Build Python services.",
            match=make_match(version=VERSION),
            **classified,
        )
    )
    pending = _new_ad(
        1,
        title="Backend Developer",
        company="Org One AS",
        description="Build Python services.",
    )
    _use_sources(monkeypatch, [_source("fake", [pending])])
    return pending


class CancellingSink(ListSink):
    def __init__(self, stage: str, cancel: CancelToken) -> None:
        super().__init__()
        self._stage = stage
        self._cancel = cancel

    def emit(self, event: RunEvent) -> None:
        super().emit(event)
        if event.stage == self._stage:
            self._cancel.cancel()


@pytest.fixture
def held_lock() -> Iterator[None]:
    lock_path = paths.run_lock_path()
    lock_path.parent.mkdir(parents=True)
    descriptor = os.open(lock_path, os.O_RDWR | os.O_CREAT)
    fcntl.flock(descriptor, fcntl.LOCK_EX)
    yield
    os.close(descriptor)


@pytest.mark.usefixtures("held_lock")
def test_should_skip_run_when_lock_is_held(store: Store) -> None:
    result = _run(store, mode=RunMode.scheduled)

    assert (result.status, result.mode, store.last_run()) == (
        "locked",
        RunMode.scheduled,
        None,
    )


def test_should_stop_before_model_stage_when_cancelled(
    store: Store, monkeypatch: pytest.MonkeyPatch
) -> None:
    cancel = CancelToken()
    sink = CancellingSink("source_done", cancel)
    _use_sources(monkeypatch, [_source("fake", [_new_ad(1)])])
    provider = FakeProvider()

    result = _run(store, provider=provider, events=sink, cancel=cancel)

    last = store.last_run()
    assert last is not None
    assert (result.status, last.status, provider.prompts) == (
        "cancelled",
        "cancelled",
        [],
    )


def test_should_write_usage_per_provider_call(
    store: Store, monkeypatch: pytest.MonkeyPatch
) -> None:
    _use_two_new_ads(monkeypatch)
    provider = FakeProvider([make_assessment(), RuntimeError("provider crashed")])

    with pytest.raises(RuntimeError):
        _run(store, provider=provider)

    assert [day.calls for day in store.usage_days("2000-01-01")] == [1]


def test_should_return_reported_ids_without_marking_them_reported(
    store: Store, monkeypatch: pytest.MonkeyPatch
) -> None:
    _use_sources(monkeypatch, [_source("fake", [_new_ad(1)])])

    result = _run(store)

    assert (result.reported_ids, store.reported_ads("2000-01-01")) == (
        ("fake:1",),
        [],
    )


def test_should_classify_duplicate_rows_once(
    store: Store, monkeypatch: pytest.MonkeyPatch
) -> None:
    finn_ad = _new_ad(
        1,
        id="finn:1",
        source="finn",
        title="Backend Developer",
        company="Org One AS",
        description="Build Python services for customers and internal teams.",
    )
    direct = _new_ad(
        2,
        id="ashby:example-one:1",
        source="ashby:example-one",
        title="Backend Developer",
        company="Org One AS",
        description="Build Python services.",
    )
    _use_sources(monkeypatch, [_source("fake", [finn_ad, direct])])
    provider = FakeProvider()

    _run(store, provider=provider)

    assert (len(provider.prompts), {ad.label for ad in store.active_ads()}) == (
        1,
        {"none"},
    )


def test_should_reuse_existing_duplicate_classification(
    store: Store, monkeypatch: pytest.MonkeyPatch
) -> None:
    pending = _seed_reusable_pair(store, monkeypatch)
    provider = FakeProvider()

    _run(store, provider=provider)

    labels = {ad.id: ad.label for ad in store.active_ads()}
    assert (provider.prompts, labels[pending.id]) == ([], "junior")


def test_should_classify_each_ad_once_across_runs(
    store: Store, monkeypatch: pytest.MonkeyPatch
) -> None:
    _use_sources(monkeypatch, [_source("fake", [_new_ad(1)])])
    provider = FakeProvider()

    _run(store, provider=provider)
    _run(store, provider=provider)

    assert len(provider.prompts) == 1
