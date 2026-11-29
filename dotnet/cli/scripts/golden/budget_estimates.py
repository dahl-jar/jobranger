from __future__ import annotations

import argparse
import json
import tempfile
from datetime import date
from pathlib import Path

from jobranger import budget
from jobranger.matching.recheck import estimate_recheck
from jobranger.providers.prices import ModelSpec, spec_for
from jobranger.settings import PriceOverride
from jobranger.storage.store import Store

TODAY = date(2026, 10, 15)
PROVIDER = "openrouter"
MODEL = "any"
PRICE = PriceOverride(input_per_mtok=10, output_per_mtok=10)
USD_PLACES = 12
RECHECK_ADS = 3
RECHECK_SYSTEM_CHARS = 4_001
RECHECK_SPEC = ModelSpec(
    input=1.0,
    output=2.0,
    cache_read=0.1,
    cache_write_5m=1.25,
    cache_write_1h=2.0,
    supports_effort=False,
)


class OutdatedCount:
    def __init__(self, ads: int) -> None:
        self.ads = ads

    def count_outdated(self, version: str) -> int:
        return self.ads


def usd(value: float) -> float:
    return round(value, USD_PLACES)


def prices(spec: ModelSpec) -> dict[str, float]:
    return spec.model_dump(exclude={"supports_effort"})


def estimates(folder: Path) -> dict[str, object]:
    spec = spec_for(PROVIDER, MODEL, PRICE)
    if spec is None:
        msg = "price override gave no model spec"
        raise ValueError(msg)
    store = Store(folder / "empty.db")
    cache_write = budget._cache_write_cost(spec)
    recheck = estimate_recheck(
        OutdatedCount(RECHECK_ADS), "golden", RECHECK_SYSTEM_CHARS, RECHECK_SPEC
    )
    return {
        "prices": prices(spec),
        "cache_write_usd": usd(cache_write),
        "ad_cost_usd": {
            "single": usd(budget.estimate_ad_cost(store, spec, TODAY, batch=False)),
            "batch": usd(budget.estimate_ad_cost(store, spec, TODAY, batch=True)),
        },
        "recheck": {
            "prices": prices(RECHECK_SPEC),
            "ads": recheck.ads,
            "system_chars": RECHECK_SYSTEM_CHARS,
            "cost_usd": usd(recheck.cost_usd or 0.0),
        },
    }


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path, required=True)
    arguments = parser.parse_args()
    out: Path = arguments.out
    out.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="jobranger-budget-") as temp:
        value = estimates(Path(temp))
    out.write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
