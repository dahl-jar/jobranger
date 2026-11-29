from __future__ import annotations

from datetime import date
from typing import TYPE_CHECKING

import pytest
from factories import (
    CALL_USAGE,
    FAKE_LIMITS,
    FAKE_VERSION,
    FakeProvider,
    ListSink,
    make_ad,
    make_assessment,
    make_match,
    targets,
)

from jobranger.events import CancelToken, RunMode
from jobranger.matching.assessment import Check
from jobranger.matching.classify import (
    Classification,
    ClassifyContext,
    StopReason,
    classify_ads,
    to_classification,
)
from jobranger.matching.profile import Profile, education_ids, evidence_ids
from jobranger.providers.base import ProviderError, ProviderErrorKind, StopKind
from jobranger.settings import AppConfig, ProfileRef
from jobranger.storage.store import Store

if TYPE_CHECKING:
    from pathlib import Path

TODAY = date(2026, 10, 9)
SYSTEM = "Locked rules, guidance, limits and profile."


def _context(
    tmp_path: Path,
    provider: FakeProvider,
    profile: Profile,
    cancel: CancelToken | None = None,
) -> ClassifyContext:
    config = AppConfig(
        profile=ProfileRef(path=tmp_path / "profile.yaml"), targets=targets()
    )
    return ClassifyContext(
        store=Store(tmp_path / "ads.db"),
        config=config,
        provider=provider,
        system=SYSTEM,
        evidence=evidence_ids(profile),
        education=education_ids(profile),
        version=FAKE_VERSION,
        mode=RunMode.manual,
        events=ListSink(),
        cancel=cancel or CancelToken(),
        today=TODAY,
        sleep=lambda seconds: None,
        monotonic=lambda: 0.0,
    )


def _ads(count: int) -> list:
    return [
        make_ad(id=f"finn:{index}", source_id=str(index), match=None)
        for index in range(1, count + 1)
    ]


def _convert(profile: Profile, title: str = "Utvikler", **overrides: object) -> object:
    return to_classification(
        make_assessment(**overrides),
        make_ad(title=title),
        evidence_ids(profile),
        education_ids(profile),
        FAKE_LIMITS,
        FAKE_VERSION,
    )


def test_should_send_one_ad_per_provider_call(
    tmp_path: Path, fake_profile: Profile
) -> None:
    provider = FakeProvider()

    classify_ads(_ads(3), _context(tmp_path, provider, fake_profile))

    assert [
        [ad_id for ad_id in ("finn:1", "finn:2", "finn:3") if ad_id in prompt.user]
        for prompt in provider.prompts
    ] == [["finn:1"], ["finn:2"], ["finn:3"]]
    assert [prompt.system for prompt in provider.prompts] == [SYSTEM] * 3
    assert all(TODAY.isoformat() in prompt.user for prompt in provider.prompts)


def test_should_keep_ad_pending_when_provider_raises(
    tmp_path: Path, fake_profile: Profile
) -> None:
    provider = FakeProvider([ProviderError(ProviderErrorKind.server, "unavailable")])
    context = _context(tmp_path, provider, fake_profile)

    result = classify_ads(_ads(2), context)

    assert (result.stopped, result.pending, result.failed) == (
        StopReason.provider_down,
        2,
        (),
    )

    rejected = FakeProvider([ProviderError(ProviderErrorKind.auth, "bad key")])

    auth_result = classify_ads(
        _ads(1), _context(tmp_path / "auth", rejected, fake_profile)
    )

    assert auth_result.stopped == StopReason.auth


def test_should_record_usage_through_budget_after_each_call(
    tmp_path: Path, fake_profile: Profile
) -> None:
    provider = FakeProvider(
        [make_assessment(), ProviderError(ProviderErrorKind.server, "down")]
    )
    context = _context(tmp_path, provider, fake_profile)

    result = classify_ads(_ads(2), context)

    days = context.store.usage_days(TODAY.isoformat())
    assert [(day.calls, day.ads_checked) for day in days] == [(1, 1)]
    assert result.usage == CALL_USAGE


def test_should_stop_classifying_when_cancelled(
    tmp_path: Path, fake_profile: Profile
) -> None:
    cancel = CancelToken()
    cancel.cancel()
    provider = FakeProvider()

    result = classify_ads(_ads(2), _context(tmp_path, provider, fake_profile, cancel))

    assert (result.stopped, result.pending, provider.prompts) == (
        StopReason.cancelled,
        2,
        [],
    )


@pytest.mark.parametrize(
    ("summary", "flagged", "expected"),
    [
        (
            "It requires a bachelor's or master's degree in IT.",
            False,
            (False, "strong"),
        ),
        (
            "It requires a master's degree or equivalent practical experience.",
            False,
            (False, "strong"),
        ),
        (
            "Applicants with a relevant master's degree are preferred.",
            False,
            (False, "strong"),
        ),
        ("The role does not require a master's degree.", False, (False, "strong")),
        (
            "A master's degree is not mandatory; a bachelor's degree is accepted.",
            False,
            (False, "strong"),
        ),
        (
            "The role requires a relevant master's degree.",
            False,
            (True, "unsuitable"),
        ),
        (
            "The role requires a master’s degree.",
            False,
            (True, "unsuitable"),
        ),
        ("", False, (False, "strong")),
        ("Build Java services.", True, (True, "unsuitable")),
    ],
)
def test_should_preserve_degree_alternatives(
    fake_profile: Profile, summary: str, flagged: bool, expected: tuple[bool, str]
) -> None:
    result = _convert(fake_profile, summary=summary, requires_master=flagged)

    assert (result.requires_master, result.match.status) == expected


def test_should_copy_assessment_fields_into_classification(
    fake_profile: Profile,
) -> None:
    result = _convert(fake_profile)

    assert result == Classification(
        label="none",
        summary="Build Java services. A bachelor's degree is accepted.",
        requires_master=False,
        is_programming_job=True,
        display_title="Backend Developer",
        role_type="backend",
        technologies=("Java", "Spring Boot"),
        requirements=("Bachelor's degree",),
        match=make_match(),
        checks=(Check(text="Java and Spring Boot services", state="met"),),
    )


def test_should_fail_truncated_reply_even_with_parsed_body(
    tmp_path: Path, fake_profile: Profile
) -> None:
    provider = FakeProvider([(StopKind.truncated, make_assessment())])

    result = classify_ads(_ads(1), _context(tmp_path, provider, fake_profile))

    assert result.failed == ("finn:1",)

    invalid = FakeProvider([StopKind.invalid])

    invalid_result = classify_ads(
        _ads(1), _context(tmp_path / "invalid", invalid, fake_profile)
    )

    assert (invalid_result.failed, len(invalid.prompts)) == (("finn:1",), 1)
