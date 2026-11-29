from __future__ import annotations

from datetime import date

import pytest
from factories import (
    FAKE_LIMITS,
    FAKE_VERSION,
    classification_payload,
    make_ad,
    make_match,
    targets,
)

from jobranger.matching.rules import (
    MASTER_RULE,
    SENIOR_UNSUITABLE_RULE,
    YEAR_CAP_RULE,
    band_of,
    decode_match,
    encode_match,
    hidden_reason,
    is_stale,
    limit_rules,
    max_years,
    parse_match,
)
from jobranger.settings import Limits

EVIDENCE_IDS = frozenset(
    {
        "education",
        "work_frontend",
        "work_data",
        "java_project",
        "cloud_project",
        "django_project",
        "android_project",
        "cpp_project",
    }
)
EDUCATION_IDS = frozenset({"education"})
TODAY = date(2026, 10, 9)
MISSING = object()
FRONTEND = {"subfields": ("frontend",)}


def _parse(payload: object, limits: Limits = FAKE_LIMITS) -> object:
    return parse_match(payload, EVIDENCE_IDS, EDUCATION_IDS, limits, FAKE_VERSION)


def _match_payload(**overrides: object) -> dict[str, object]:
    payload = dict(classification_payload()["match"])
    payload.update(overrides)
    return {key: value for key, value in payload.items() if value is not MISSING}


@pytest.mark.parametrize(
    "overrides",
    [
        {"status": "excellent"},
        {"evidence": []},
        {"evidence": ["education"]},
        {"status": "stretch", "evidence": ["education"]},
        {"evidence": ["sap_certification"]},
        {"evidence": "java_project"},
        {"reason": " "},
        {"reason": 42},
        {"gaps": "none"},
        {"blockers": None},
        {"blockers": [42]},
        {"is_low_code": "false"},
        {"required_experience_years": "3"},
        {"required_experience_years": True},
        {"required_experience_years": -1},
        {"required_experience_years": float("inf")},
        {"required_experience_years": float("nan")},
        {"status": MISSING},
        {"reason": MISSING},
        {"evidence": MISSING},
        {"gaps": MISSING},
        {"blockers": MISSING},
        {"is_low_code": MISSING},
        {"required_experience_years": MISSING},
    ],
)
def test_should_reject_invalid_match(overrides: dict[str, object]) -> None:
    assert _parse(_match_payload(**overrides)) is None


@pytest.mark.parametrize(
    ("overrides", "status"),
    [
        ({"blockers": ["Mandatory SAP experience not documented"]}, "unsuitable"),
        ({"is_low_code": True}, "unsuitable"),
        ({"required_experience_years": 1.5}, "unsuitable"),
        ({"gaps": ["Norwegian needs confirmation"]}, "stretch"),
        ({"required_experience_years": 0}, "strong"),
        ({"required_experience_years": 0.5}, "strong"),
        ({"required_experience_years": 1}, "strong"),
    ],
)
def test_should_demote_hard_mismatch(overrides: dict[str, object], status: str) -> None:
    result = _parse(_match_payload(**overrides))

    assert result == make_match(status=status, **_tuples(overrides))


def test_should_preserve_assessment_when_serializing() -> None:
    match = make_match(status="stretch", gaps=("Qt experience not documented",))

    assert decode_match(encode_match(match)) == match


@pytest.mark.parametrize(
    ("published", "stale"),
    [
        ("2026-07-10T00:00:00+00:00", True),
        ("2026-07-11", False),
        (None, False),
        ("Snarest", False),
    ],
    ids=["91 days", "90 days", "undated", "malformed"],
)
def test_should_mark_ad_published_over_ninety_days_ago_stale(
    published: str | None, stale: bool
) -> None:
    assert is_stale(make_ad(published=published), TODAY) is stale


@pytest.mark.parametrize(
    ("years", "expected"),
    [(0, "0-1"), (1, "0-1"), (1.5, "1-3"), (4, "3-6"), (6, "3-6"), (7, "6+")],
)
def test_should_place_required_years_in_band(years: float, expected: str) -> None:
    assert band_of(years) == expected


def test_should_render_max_years_from_highest_selected_band() -> None:
    assert max_years(Limits(years=frozenset({"0-1", "3-6"}))) == 6
    assert max_years(Limits(years=frozenset({"0-1", "6+"}))) is None
    assert max_years(Limits(years=frozenset())) == 0


def test_should_render_only_limit_lines() -> None:
    rules = limit_rules(Limits(levels=frozenset({"junior"}), years=frozenset({"1-3"})))

    assert rules == "\n".join(
        [YEAR_CAP_RULE.format(years="3 years"), SENIOR_UNSUITABLE_RULE, MASTER_RULE]
    )

    with_senior = limit_rules(Limits(levels=frozenset({"junior", "senior"})))
    without = limit_rules(Limits(levels=frozenset({"junior", "mid"})))

    assert (
        "Senior and lead roles are unsuitable" in with_senior,
        "Senior and lead roles are unsuitable" in without,
    ) == (False, True)
    assert "The search accepts these levels: Junior, Senior." in with_senior
    assert "Mandatory completed master's" not in limit_rules(Limits(hide_masters=False))


def _tuples(overrides: dict[str, object]) -> dict[str, object]:
    return {
        key: tuple(value) if isinstance(value, list) else value
        for key, value in overrides.items()
    }


@pytest.mark.parametrize(
    ("overrides", "target_args", "hidden"),
    [
        (
            {"is_programming_job": False, "role_type": None},
            FRONTEND,
            ("other", "Other area: Other"),
        ),
        ({"role_type": "backend"}, FRONTEND, ("role", "Other area: Backend")),
        ({"requires_master": True}, FRONTEND, ("masters", "Master's required")),
        (
            {"match": None},
            FRONTEND,
            ("other", "Not checked against your profile yet"),
        ),
        (
            {"match": make_match(is_low_code=True)},
            FRONTEND,
            ("other", make_match().reason),
        ),
        (
            {"match": make_match(status="unknown")},
            FRONTEND,
            ("other", make_match().reason),
        ),
        ({"role_type": "backend"}, {"subfields": ("backend",)}, None),
        ({"role_type": "general_software"}, {"subfields": ()}, None),
        (
            {"location": "Oslo"},
            {"places": ("Bergen",), "relocate": False},
            ("place", "Outside Bergen"),
        ),
        (
            {"location": "Mo i Rana kommune"},
            {"places": ("Mo i Rana",), "relocate": False},
            None,
        ),
        ({"location": ""}, {"places": ("Bergen",), "relocate": False}, None),
        (
            {"match": make_match(required_experience_years=4)},
            {"limits": Limits(years=frozenset({"0-1", "1-3", "6+"}))},
            ("years", "Requires 4 years"),
        ),
        (
            {"match": make_match(required_experience_years=None)},
            {"limits": Limits(years=frozenset({"0-1"}))},
            None,
        ),
        ({"label": "senior"}, {"limits": Limits(levels=frozenset({"senior"}))}, None),
        ({"requires_master": True}, {"limits": Limits(hide_masters=False)}, None),
        (
            {"label": "lead", "match": make_match(required_experience_years=8)},
            {"limits": Limits(levels=frozenset({"junior", "mid"}))},
            ("senior", "Asks for Tech lead level"),
        ),
        (
            {"match": make_match(version="outdated")},
            {},
            ("other", make_match().reason),
        ),
        (
            {"match": make_match(status="unsuitable", blockers=("SAP required",))},
            {},
            ("other", "SAP required"),
        ),
    ],
    ids=[
        "not programming",
        "role",
        "masters",
        "no match",
        "low code",
        "unknown",
        "role in selected subfields",
        "general software without subfields",
        "outside places",
        "multi-word place",
        "empty location",
        "years above band",
        "unstated years",
        "senior level selected",
        "masters shown",
        "senior level not selected",
        "stale version",
        "blocker detail",
    ],
)
def test_should_give_hidden_kind_and_detail(
    overrides: dict[str, object],
    target_args: dict[str, object],
    hidden: tuple[str, str] | None,
) -> None:
    result = hidden_reason(make_ad(**overrides), FAKE_VERSION, targets(**target_args))

    assert (result and (result.kind, result.detail)) == hidden
