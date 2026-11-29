from __future__ import annotations

import httpx
import pytest

from jobranger.net.retry import get_with_retry

NO_DELAYS = (0.0, 0.0)


def test_should_raise_after_final_attempt() -> None:
    attempts: list[int] = []
    status = 503

    def respond(request: httpx.Request) -> httpx.Response:
        attempts.append(1)
        return httpx.Response(status)

    client = httpx.Client(transport=httpx.MockTransport(respond))

    with pytest.raises(httpx.HTTPStatusError):
        get_with_retry(client, "https://example.test/feed", delays=NO_DELAYS)

    assert len(attempts) == 3

    attempts.clear()
    status = 404

    with pytest.raises(httpx.HTTPStatusError):
        get_with_retry(client, "https://example.test/missing", delays=NO_DELAYS)

    assert len(attempts) == 1
