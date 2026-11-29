from __future__ import annotations

import pytest

from jobranger.providers.prices import ModelSpec, cost_usd, spec_for

SONNET = "claude-sonnet-5-5"
MTOK = 1_000_000


def _sonnet() -> ModelSpec:
    spec = spec_for("anthropic", SONNET, None)
    assert spec is not None
    return spec


def _cost(spec: ModelSpec, **tokens: int) -> float:
    counts = {
        "input_tokens": 0,
        "cache_write_5m": 0,
        "cache_write_1h": 0,
        "cache_read": 0,
        "output_tokens": 0,
        "batch": False,
    }
    return cost_usd(spec, **{**counts, **tokens})


def test_should_price_sonnet_cache_reads_at_five_percent_of_input() -> None:
    assert _cost(_sonnet(), cache_read=MTOK) == pytest.approx(0.10)


def test_should_halve_cost_for_batch_requests() -> None:
    assert _cost(_sonnet(), output_tokens=MTOK, batch=True) == pytest.approx(5.0)
