from __future__ import annotations

from typing import TYPE_CHECKING

import anthropic
import httpx2
import pytest
from factories import (
    ANTHROPIC_TEST_KEY,
    BLANK_KEY_IDS,
    BLANK_KEYS,
    ELSEWHERE_URL,
    MASKED_KEY_MESSAGE,
    NON_ASCII_KEY_IDS,
    NON_ASCII_KEYS,
    PROMPT,
    Recorder,
    anthropic_client,
    anthropic_message,
    anthropic_model,
    make_assessment,
    route_sdk_network,
)

from jobranger.matching.assessment import AdAssessment
from jobranger.providers.anthropic import AnthropicProvider
from jobranger.providers.base import (
    DETAIL_MAX_CHARS,
    KEY_FRAGMENT_CHARS,
    ProviderError,
    StopKind,
)
from jobranger.providers.prices import spec_for

if TYPE_CHECKING:
    from collections.abc import Callable

SONNET = "claude-sonnet-5-5"
HAIKU_4_5 = "claude-haiku-4-5"
UNLISTED = "claude-unlisted"
USAGE_OF_DEFAULT_REPLY = (1, 500, 0, 2500, 400)
MTOK = 1_000_000
FULLWIDTH_OFFSET = 0xFEE0
KEY_GROUP_CHARS = 10


def _bad_request(message: str) -> dict[str, object]:
    return {
        "type": "error",
        "error": {"type": "invalid_request_error", "message": message},
    }


def _reply(**overrides: object) -> dict[str, object]:
    return anthropic_message(make_assessment().model_dump_json(), **overrides)


def _provider(
    handler: Callable[[httpx2.Request], httpx2.Response], model: str = SONNET
) -> AnthropicProvider:
    return AnthropicProvider(
        api_key=ANTHROPIC_TEST_KEY,
        model=model,
        spec=spec_for("anthropic", model, None),
        client=anthropic_client(handler),
    )


def _sent(model: str = SONNET) -> dict[str, object]:
    recorder = Recorder(200, _reply())
    provider = _provider(recorder, model)

    provider.classify(PROMPT, AdAssessment)

    return recorder.sent()


def test_should_send_system_prompt_as_cached_block() -> None:
    sent = _sent()

    assert sent["system"] == [
        {"type": "text", "text": PROMPT.system, "cache_control": {"type": "ephemeral"}}
    ]
    assert sent["model"] == SONNET
    assert sent["messages"] == [{"role": "user", "content": PROMPT.user}]
    assert sent["output_config"] == {
        "effort": "low",
        "format": {
            "type": "json_schema",
            "schema": anthropic.transform_schema(AdAssessment),
        },
    }
    assert "effort" not in _sent(HAIKU_4_5)["output_config"]


@pytest.mark.parametrize(
    ("reply", "model", "stop", "expected", "cost"),
    [
        (
            {
                "cache_creation_input_tokens": 300,
                "cache_creation": {
                    "ephemeral_5m_input_tokens": 200,
                    "ephemeral_1h_input_tokens": 100,
                },
                "cache_read_input_tokens": 2500,
            },
            SONNET,
            StopKind.done,
            (1, 500, 300, 2500, 400),
            None,
        ),
        (
            {
                "cache_creation_input_tokens": None,
                "cache_creation": None,
                "cache_read_input_tokens": None,
            },
            SONNET,
            StopKind.done,
            (1, 500, 0, 0, 400),
            None,
        ),
        (
            {
                "input_tokens": 0,
                "cache_read_input_tokens": 0,
                "output_tokens": 0,
                "cache_creation_input_tokens": 2 * MTOK,
                "cache_creation": {
                    "ephemeral_5m_input_tokens": MTOK,
                    "ephemeral_1h_input_tokens": MTOK,
                },
            },
            SONNET,
            StopKind.done,
            (1, 0, 2 * MTOK, 0, 0),
            (True, 6.5),
        ),
        (
            {
                "input_tokens": 0,
                "cache_read_input_tokens": 0,
                "output_tokens": 0,
                "cache_creation_input_tokens": MTOK,
                "cache_creation": None,
            },
            SONNET,
            StopKind.done,
            (1, 0, MTOK, 0, 0),
            (True, 2.5),
        ),
        ({}, UNLISTED, StopKind.done, USAGE_OF_DEFAULT_REPLY, (False, 0.0)),
        (
            {"stop_reason": "refusal"},
            SONNET,
            StopKind.refusal,
            USAGE_OF_DEFAULT_REPLY,
            None,
        ),
        ({"text": "not json"}, SONNET, StopKind.invalid, USAGE_OF_DEFAULT_REPLY, None),
    ],
    ids=[
        "cache breakdown",
        "no cache fields",
        "priced cache writes",
        "cache writes without breakdown",
        "unpriced model",
        "refusal",
        "invalid json",
    ],
)
def test_should_count_tokens_from_reply(
    reply: dict[str, object],
    model: str,
    stop: StopKind,
    expected: tuple[int, ...],
    cost: tuple[bool, float] | None,
) -> None:
    fields = dict(reply)
    text = fields.pop("text", None)
    body = _reply(**fields)
    if text is not None:
        body["content"] = [{"type": "text", "text": text}]
    provider = _provider(Recorder(200, body), model)

    result = provider.classify(PROMPT, AdAssessment)

    usage = result.usage
    assert result.stop == stop
    assert (
        usage.calls,
        usage.input_tokens,
        usage.cache_write_tokens,
        usage.cache_read_tokens,
        usage.output_tokens,
    ) == expected
    if cost is not None:
        assert (usage.priced, usage.cost_usd) == pytest.approx(cost)


@pytest.mark.parametrize(
    ("status", "shown"),
    [
        (400, ANTHROPIC_TEST_KEY),
        (400, ANTHROPIC_TEST_KEY.upper()),
        (400, ANTHROPIC_TEST_KEY.replace("-", "%2D")),
        (400, f"{'a' * (DETAIL_MAX_CHARS - 3)}{ANTHROPIC_TEST_KEY}"),
        (
            400,
            " ".join(
                ANTHROPIC_TEST_KEY[start : start + KEY_GROUP_CHARS]
                for start in range(0, len(ANTHROPIC_TEST_KEY), KEY_GROUP_CHARS)
            ),
        ),
        (400, ANTHROPIC_TEST_KEY[-KEY_FRAGMENT_CHARS:]),
        (400, ANTHROPIC_TEST_KEY.replace("-", "%252D")),
        (
            400,
            "".join(chr(ord(char) + FULLWIDTH_OFFSET) for char in ANTHROPIC_TEST_KEY),
        ),
        (400, ANTHROPIC_TEST_KEY.replace("-", "&#45;")),
        (400, f"invalid key {ANTHROPIC_TEST_KEY}"),
        (401, MASKED_KEY_MESSAGE),
    ],
    ids=[
        "exact",
        "uppercased",
        "url-encoded",
        "across the cut",
        "spaced every 10 chars",
        "last 12 chars",
        "double url-encoded",
        "fullwidth",
        "html entity dash",
        "inside a sentence",
        "auth error",
    ],
)
def test_should_leave_provider_detail_out_of_error_when_it_contains_the_key(
    status: int, shown: str
) -> None:
    provider = _provider(Recorder(status, _bad_request(shown)))

    with pytest.raises(ProviderError) as raised:
        provider.classify(PROMPT, AdAssessment)

    assert raised.value.message == f"HTTP {status}"


def _live_provider() -> AnthropicProvider:
    return AnthropicProvider(api_key=ANTHROPIC_TEST_KEY, model=SONNET, spec=None)


def test_should_send_saved_key_with_request_timeout(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    recorder = Recorder(200, anthropic_model(SONNET))
    route_sdk_network(monkeypatch, recorder)
    provider = _live_provider()

    provider.check_key()

    request = recorder.requests[-1]
    assert (request.headers.get("x-api-key"), request.extensions["timeout"]) == (
        ANTHROPIC_TEST_KEY,
        {"connect": 120, "read": 120, "write": 120, "pool": 120},
    )


def test_should_send_key_without_surrounding_whitespace(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    recorder = Recorder(200, anthropic_model(SONNET))
    route_sdk_network(monkeypatch, recorder)
    provider = AnthropicProvider(
        api_key=f"  {ANTHROPIC_TEST_KEY}\n", model=SONNET, spec=None
    )

    provider.check_key()

    assert recorder.requests[-1].headers.get("x-api-key") == ANTHROPIC_TEST_KEY


def test_should_call_official_api_when_base_url_env_points_elsewhere(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    recorder = Recorder(200, anthropic_model(SONNET))
    route_sdk_network(monkeypatch, recorder)
    monkeypatch.setenv("ANTHROPIC_BASE_URL", ELSEWHERE_URL)
    provider = _live_provider()

    provider.check_key()

    assert str(recorder.requests[-1].url) == (
        f"https://api.anthropic.com/v1/models/{SONNET}"
    )


@pytest.mark.parametrize("api_key", BLANK_KEYS, ids=BLANK_KEY_IDS)
def test_should_refuse_empty_api_key(api_key: str) -> None:
    with pytest.raises(ValueError, match="^Anthropic needs an API key$"):
        AnthropicProvider(
            api_key=api_key,
            model=SONNET,
            spec=None,
            client=anthropic_client(Recorder(200, {})),
        )


@pytest.mark.parametrize("api_key", NON_ASCII_KEYS, ids=NON_ASCII_KEY_IDS)
def test_should_refuse_non_ascii_api_key(api_key: str) -> None:
    with pytest.raises(ValueError, match="^Anthropic API key must be printable ASCII$"):
        AnthropicProvider(
            api_key=api_key,
            model=SONNET,
            spec=None,
            client=anthropic_client(Recorder(200, {})),
        )
