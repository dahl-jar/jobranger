from __future__ import annotations

import json
import logging
import time
from contextlib import contextmanager
from dataclasses import replace
from datetime import UTC, datetime, tzinfo
from typing import TYPE_CHECKING

import httpx
import keyring
import pytest
from factories import (
    FIXTURES,
    MemoryKeyring,
    make_ad,
    make_match,
    targets,
)
from mail_fakes import (
    ADDRESS,
    RESEND_EMAIL,
    RESEND_KEY,
    SMTP_EMAIL,
    SMTP_PASSWORD,
    FakeSMTP,
    ResendRecorder,
)

from jobranger.delivery import deliver
from jobranger.events import RunMode
from jobranger.logging_setup import FIELDS_ATTR, JsonFormatter
from jobranger.matching.guidance import DEFAULT_TEXT
from jobranger.matching.profile import load_profile
from jobranger.matching.prompt import assessment_version, build_system
from jobranger.matching.rules import limit_rules
from jobranger.pipeline import RunResult
from jobranger.settings import (
    AppConfig,
    EmailConfig,
    NotifyConfig,
    ProfileRef,
)
from jobranger.storage.store import Store

if TYPE_CHECKING:
    from collections.abc import Iterator
    from pathlib import Path

    from jobranger.ads.models import Ad

NOW = datetime(2026, 10, 9, 3, 0, tzinfo=UTC)
CONFIG = AppConfig(
    profile=ProfileRef(path=FIXTURES / "profile_user.yaml"),
    targets=targets(),
    notify=NotifyConfig(website=False, email=RESEND_EMAIL),
)
VERSION = assessment_version(
    build_system(
        DEFAULT_TEXT,
        limit_rules(CONFIG.targets.limits),
        load_profile(FIXTURES / "profile_user.yaml"),
    )
)


@pytest.fixture(autouse=True)
def secrets(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> Iterator[None]:
    monkeypatch.setenv("JOBRANGER_CONFIG_DIR", str(tmp_path / "config"))
    backend = MemoryKeyring()
    backend.set_password("jobranger", "resend_api_key", RESEND_KEY)
    backend.set_password("jobranger", "smtp_password", SMTP_PASSWORD)
    with _use_keyring(backend):
        yield


@pytest.fixture(autouse=True)
def oslo_time(monkeypatch: pytest.MonkeyPatch) -> Iterator[None]:
    monkeypatch.setenv("TZ", "Europe/Oslo")
    time.tzset()
    yield
    monkeypatch.undo()
    time.tzset()


@contextmanager
def _use_keyring(backend: MemoryKeyring) -> Iterator[None]:
    previous = keyring.get_keyring()
    keyring.set_keyring(backend)
    try:
        yield
    finally:
        keyring.set_keyring(previous)


def _ad(**overrides: object) -> Ad:
    return make_ad(match=make_match(version=VERSION), **overrides)


def _store(tmp_path: Path, *ads: Ad) -> Store:
    store = Store(tmp_path / "ads.db")
    for ad in ads:
        store.upsert_ad(ad)
    return store


def _result(*ads: Ad, run_id: int = 1, **overrides: object) -> RunResult:
    result = RunResult(
        run_id=run_id,
        status="completed",
        mode=RunMode.scheduled,
        new_ads=len(ads),
        reported_ids=tuple(ad.id for ad in ads),
        sources_read=("finn",),
        version=VERSION,
    )
    return replace(result, **overrides)


def _config(website: bool = False, email: EmailConfig = RESEND_EMAIL) -> AppConfig:
    return CONFIG.model_copy(
        update={"notify": NotifyConfig(website=website, email=email)}
    )


def test_should_send_through_smtp_when_via_is_smtp(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    server = FakeSMTP().install(monkeypatch)
    ad = _ad()

    deliver(
        _config(email=SMTP_EMAIL),
        _store(tmp_path, ad),
        _result(ad),
        ResendRecorder().client(),
        NOW,
    )

    assert (server.messages[0]["To"], server.logins) == (
        ADDRESS,
        [(ADDRESS, SMTP_PASSWORD)],
    )


def test_should_log_email_failure_type_without_reason(
    tmp_path: Path, caplog: pytest.LogCaptureFixture
) -> None:
    ad = _ad()

    def refuse(request: httpx.Request) -> httpx.Response:
        raise httpx.ConnectError("connection refused", request=request)

    client = httpx.Client(transport=httpx.MockTransport(refuse))

    with caplog.at_level(logging.INFO, logger="jobranger.delivery"):
        deliver(_config(), _store(tmp_path, ad), _result(ad), client, NOW)

    assert [
        (record.msg, getattr(record, FIELDS_ATTR))
        for record in caplog.records
        if record.name == "jobranger.delivery"
    ] == [
        (
            "email.failed",
            {"error_type": "ConnectError", "failure": "resend_unreachable"},
        )
    ]


def test_should_log_failure_category_and_status(
    tmp_path: Path, caplog: pytest.LogCaptureFixture
) -> None:
    ad = _ad()
    recorder = ResendRecorder(422, {"message": "Invalid `to` field LEAK"})

    with caplog.at_level(logging.INFO, logger="jobranger.delivery"):
        deliver(_config(), _store(tmp_path, ad), _result(ad), recorder.client(), NOW)

    [line] = [
        JsonFormatter().format(record)
        for record in caplog.records
        if record.name == "jobranger.delivery"
    ]
    entry = json.loads(line)
    assert (
        {key: entry.get(key) for key in ("failure", "status", "error_type")},
        "LEAK" in line,
    ) == (
        {"failure": "resend_rejected", "status": 422, "error_type": "EmailError"},
        False,
    )


class _FrozenDatetime(datetime):
    @classmethod
    def now(cls, tz: tzinfo | None = None) -> _FrozenDatetime:
        return cls.fromisoformat(NOW.isoformat())
