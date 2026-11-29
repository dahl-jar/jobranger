from __future__ import annotations

from typing import TYPE_CHECKING

import httpx
import pytest
from factories import FakeClock

from jobranger.ads.apply_link import (
    APPLY_CHECK_DEADLINE_SECONDS,
    STATUS_ACTIVE,
    STATUS_BLOCKED,
    STATUS_EXPIRED,
    STATUS_UNKNOWN,
    check_apply_link,
    is_public_address,
)

if TYPE_CHECKING:
    from collections.abc import Iterator

HUB_URL = "https://thehub.io/jobs/abc123"
FINN_APPLY_URL = "https://www.finn.no/job-apply/1234/apply"
PUBLIC_ADDRESS = "93.184.215.14"
OVERSIZED_CHUNKS = 200


def _public(host: str) -> list[str]:
    return [PUBLIC_ADDRESS]


def _client(status: int, text: str = "") -> httpx.Client:
    def respond(request: httpx.Request) -> httpx.Response:
        return httpx.Response(status, text=text)

    return httpx.Client(transport=httpx.MockTransport(respond))


def test_should_mark_404_as_expired() -> None:
    assert check_apply_link(_client(404), HUB_URL, _public) == STATUS_EXPIRED

    expired = '{jobs:[{title:"Software Engineer",status:"EXPIRED",pumpedAt:"x"}]}'

    assert check_apply_link(_client(200, expired), HUB_URL, _public) == STATUS_EXPIRED

    active = '{jobs:[{title:"Software Engineer",status:"ACTIVE"}]}'

    assert check_apply_link(_client(200, active), HUB_URL, _public) == STATUS_ACTIVE
    assert check_apply_link(_client(503), HUB_URL, _public) == STATUS_UNKNOWN


def _redirecting_client(final_url: str, status: int) -> httpx.Client:
    def respond(request: httpx.Request) -> httpx.Response:
        if request.url.host == "www.finn.no":
            return httpx.Response(302, headers={"Location": final_url})
        return httpx.Response(status)

    return httpx.Client(transport=httpx.MockTransport(respond))


def test_should_expire_finn_apply_link_redirecting_to_closed_job() -> None:
    client = _redirecting_client("https://example.teamtailor.com/jobs/1-developer", 410)

    assert check_apply_link(client, FINN_APPLY_URL, _public) == STATUS_EXPIRED


def test_should_block_apply_link_resolving_to_loopback() -> None:
    requests: list[httpx.Request] = []

    def respond(request: httpx.Request) -> httpx.Response:
        requests.append(request)
        return httpx.Response(200)

    client = httpx.Client(transport=httpx.MockTransport(respond))

    status = check_apply_link(client, HUB_URL, lambda host: ["127.0.0.1"])

    assert status == STATUS_BLOCKED
    assert requests == []


def test_should_block_redirect_to_link_local_address() -> None:
    requests: list[str] = []

    def respond(request: httpx.Request) -> httpx.Response:
        requests.append(str(request.url))
        return httpx.Response(302, headers={"Location": "http://169.254.169.254/"})

    for follow_redirects in (False, True):
        requests.clear()
        client = httpx.Client(
            transport=httpx.MockTransport(respond), follow_redirects=follow_redirects
        )

        status = check_apply_link(client, HUB_URL, _public)

        assert status == STATUS_BLOCKED
        assert requests == [HUB_URL]


def test_should_stop_reading_slow_body_once_deadline_is_reached() -> None:
    clock = FakeClock()
    consumed: list[int] = []

    def body() -> Iterator[bytes]:
        for index in range(OVERSIZED_CHUNKS):
            consumed.append(index)
            clock.now += APPLY_CHECK_DEADLINE_SECONDS / 2
            yield b"x"

    def respond(request: httpx.Request) -> httpx.Response:
        return httpx.Response(200, content=body())

    client = httpx.Client(transport=httpx.MockTransport(respond))

    status = check_apply_link(client, HUB_URL, _public, monotonic=clock)

    assert (status, len(consumed)) == (STATUS_UNKNOWN, 2)


@pytest.mark.parametrize(
    ("address", "public"),
    [
        ("93.184.215.14", True),
        ("2606:2800:220:1::1", True),
        ("10.0.0.1", False),
        ("100.64.0.1", False),
        ("224.0.0.1", False),
        ("::ffff:10.0.0.1", False),
        ("not-an-address", False),
    ],
)
def test_should_classify_address_as_public(address: str, public: bool) -> None:
    assert is_public_address(address) is public
