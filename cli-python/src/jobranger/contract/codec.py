from __future__ import annotations

import json

from pydantic import BaseModel

from jobranger.contract.limits import (
    JSON_ENCODING,
    JSON_ENSURE_ASCII,
    JSON_SEPARATORS,
)


def encode(message: BaseModel) -> bytes:
    document = message.model_dump(mode="json", exclude_unset=True)
    text = json.dumps(
        document,
        ensure_ascii=JSON_ENSURE_ASCII,
        separators=JSON_SEPARATORS,
        allow_nan=False,
    )
    return text.encode(JSON_ENCODING)
