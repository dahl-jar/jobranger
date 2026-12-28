from __future__ import annotations

import logging

LogValue = int | float | bool | str

FIELDS_ATTR = "jobranger_fields"


def log_event(
    logger: logging.Logger, level: int, event: str, /, **fields: LogValue
) -> None:
    logger.log(level, event, extra={FIELDS_ATTR: fields})
