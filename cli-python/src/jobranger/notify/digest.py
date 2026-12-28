from __future__ import annotations

from dataclasses import dataclass, field
from datetime import date, datetime
from typing import TYPE_CHECKING

from jobranger.matching.classify import StopReason

if TYPE_CHECKING:
    from jobranger.ads.models import Ad
    from jobranger.matching.rules import HiddenKind


@dataclass(frozen=True)
class DigestData:
    day: date
    ran_at: datetime
    apply_soon: list[Ad]
    new_today: list[Ad]
    hidden: dict[HiddenKind, int]
    ads_read: int
    new_ads: int
    sources_read: list[str]
    employer_pages: int
    failed_sources: list[str]
    closed_since_last: int
    budget_paused: bool
    pending: int
    max_years: float | None
    carried: list[Ad] = field(default_factory=list)
    model_stopped: StopReason | None = None
