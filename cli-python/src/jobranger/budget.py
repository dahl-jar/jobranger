from __future__ import annotations

from datetime import date, timedelta
from typing import TYPE_CHECKING

from jobranger.providers.prices import (
    AD_TOKENS_MEAN,
    OUTPUT_TOKENS_MEAN,
    PREFIX_TOKENS_MEAN,
    cost_usd,
)
from jobranger.storage.store import UsageDay

if TYPE_CHECKING:
    from jobranger.providers.base import Usage
    from jobranger.providers.prices import ModelSpec
    from jobranger.storage.store import Store

ADS_PER_CALL = 1
RECENT_DAYS = 14


def record(store: Store, usage: Usage, day: date) -> None:
    store.add_usage(day.isoformat(), usage, ads_checked=ADS_PER_CALL)


def estimate_ad_cost(store: Store, spec: ModelSpec, today: date, batch: bool) -> float:
    return max(_constant_ad_cost(spec, batch), _history_ad_cost(store, today))


def _constant_ad_cost(spec: ModelSpec, batch: bool) -> float:
    return cost_usd(
        spec,
        input_tokens=AD_TOKENS_MEAN,
        cache_write_5m=0,
        cache_write_1h=PREFIX_TOKENS_MEAN if batch else 0,
        cache_read=0 if batch else PREFIX_TOKENS_MEAN,
        output_tokens=OUTPUT_TOKENS_MEAN,
        batch=batch,
    )


def _history_ad_cost(store: Store, today: date) -> float:
    days = _checked_days(_recent_days(store, today))
    checked = sum(day.ads_checked for day in days)
    return sum(day.cost_usd for day in days) / checked if checked else 0.0


def _cache_write_cost(spec: ModelSpec) -> float:
    return cost_usd(
        spec,
        input_tokens=0,
        cache_write_5m=0,
        cache_write_1h=PREFIX_TOKENS_MEAN,
        cache_read=0,
        output_tokens=0,
        batch=False,
    )


def _recent_days(store: Store, today: date) -> list[UsageDay]:
    first = today - timedelta(days=RECENT_DAYS - 1)
    stored = {day.day: day for day in store.usage_days(first.isoformat())}
    keys = [
        (first + timedelta(days=offset)).isoformat() for offset in range(RECENT_DAYS)
    ]
    return [stored.get(key, UsageDay(key, 0, 0, 0, 0.0, 0, 0)) for key in keys]


def _checked_days(days: list[UsageDay]) -> list[UsageDay]:
    return [day for day in days if day.ads_checked > 0]
