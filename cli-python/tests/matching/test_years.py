from __future__ import annotations

import json
from typing import Any

import pytest
from factories import MESSAGES, make_match

from jobranger.matching.years import StatedYears, apply_years_guard, stated_years
from jobranger.settings import Limits

CASES: list[dict[str, Any]] = json.loads(
    (MESSAGES / "fixtures" / "matching" / "years_cases.json").read_text(
        encoding="utf-8"
    )
)
CASE_IDS = [case["id"] for case in CASES]


@pytest.mark.parametrize("case", CASES, ids=CASE_IDS)
def test_should_apply_years_guard_for_case(case: dict[str, Any]) -> None:
    expected_years = (
        None
        if case["stated_years"] is None
        else StatedYears(case["stated_years"], case["phrase"])
    )

    assert (
        stated_years(f"{case['title']}\n{case['description'] or ''}") == expected_years
    )

    match = make_match(required_experience_years=case["model_years"])
    limits = Limits(years=frozenset(case["bands"]))

    result = apply_years_guard(match, case["title"], case["description"], limits)

    assert (result.status, result.required_experience_years) == (
        case["status"],
        case["years"],
    )
