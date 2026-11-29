from __future__ import annotations

from dataclasses import replace
from datetime import date
from pathlib import Path
from typing import TYPE_CHECKING

import pytest
from factories import CALL_USAGE

from jobranger import budget
from jobranger.providers.prices import ModelSpec
from jobranger.settings import (
    AppConfig,
    ModelConfig,
    PriceOverride,
    ProfileRef,
)
from jobranger.storage.store import Store

if TYPE_CHECKING:
    pass

TODAY = date(2026, 10, 15)
PRICE = PriceOverride(input_per_mtok=10, output_per_mtok=10)
PRICED_SPEC = ModelSpec(
    input=10,
    output=10,
    cache_read=1,
    cache_write_5m=12.5,
    cache_write_1h=20,
    supports_effort=False,
)
AD_ESTIMATE_USD = 0.026866
BATCH_AD_ESTIMATE_USD = 0.068685
CACHE_WRITE_USD = 0.11632


def _config(tmp_path: Path, limit: float | None, **model: object) -> AppConfig:
    settings = {"provider": "openrouter", "model": "any", "price": PRICE, **model}
    return AppConfig(
        profile=ProfileRef(path=tmp_path / "profile.yaml"),
        model=ModelConfig.model_validate({**settings, "monthly_limit_usd": limit}),
    )


def _spend(store: Store, day: date, cost: float, checked: int = 0) -> None:
    store.add_usage(
        day.isoformat(), replace(CALL_USAGE, cost_usd=cost), ads_checked=checked
    )


def test_should_cap_batch_size_to_remaining_budget(
    tmp_path: Path, store: Store
) -> None:
    _spend(store, TODAY, 0.04)
    config = _config(tmp_path, 0.10 + CACHE_WRITE_USD)

    count = budget.affordable_count(store, config, TODAY, 0.02)

    assert count == 2


@pytest.mark.parametrize(
    ("batch", "expected"), [(False, AD_ESTIMATE_USD), (True, BATCH_AD_ESTIMATE_USD)]
)
def test_should_estimate_ad_cost_from_prefix_ad_and_reply_tokens(
    store: Store, batch: bool, expected: float
) -> None:
    estimate = budget.estimate_ad_cost(store, PRICED_SPEC, TODAY, batch=batch)

    assert estimate == pytest.approx(expected)
