from __future__ import annotations

from typing import TYPE_CHECKING

import httpx2
import pytest
from factories import (
    BLANK_KEY_IDS,
    BLANK_KEYS,
    CREDENTIAL_OLLAMA_URL,
    ELSEWHERE_URL,
    MASKED_KEY_MESSAGE,
    NON_ASCII_KEY_IDS,
    NON_ASCII_KEYS,
    OLLAMA_URL,
    OPENAI_TEST_KEY,
    PROMPT,
    ROUTER_MODEL,
    Recorder,
    make_assessment,
    openai_client,
    openai_completion,
    refuse_connection,
    route_sdk_network,
)

from jobranger.matching.assessment import AdAssessment
from jobranger.providers.base import (
    KEY_CHECK_MESSAGES,
    KeyCheck,
    ProviderError,
    ProviderErrorKind,
)
from jobranger.providers.openai_compat import OpenAICompatProvider, base_url_for
from jobranger.providers.prices import spec_for

if TYPE_CHECKING:
    from collections.abc import Callable

    from jobranger.providers.base import ProviderName

GPT_MINI = "gpt-5-mini"
OLLAMA_MODEL = "llama3.2"
FIXTURE_FOR: dict[ProviderName, str] = {
    "openai": "openai_completion.json",
    "openrouter": "openrouter_completion.json",
    "ollama": "ollama_completion.json",
}
MODEL_FOR: dict[ProviderName, str] = {
    "openai": GPT_MINI,
    "openrouter": ROUTER_MODEL,
    "ollama": OLLAMA_MODEL,
}
ERROR_BODY = {"error": {"message": "failed"}}
BAD_REQUEST_CHECK = KEY_CHECK_MESSAGES[ProviderErrorKind.bad_request].format(
    provider="OpenAI", model=GPT_MINI
)
OLLAMA_REFUSED = (
    f"Ollama at {OLLAMA_URL} refused the request (HTTP {{status}}). "
    "Check its access settings"
)
OLLAMA_NOT_RUNNING = f"No Ollama answered at {OLLAMA_URL}. Start it with: ollama serve"


def _reply(kind: ProviderName = "openai", **choice: object) -> dict[str, object]:
    body = make_assessment().model_dump_json()
    return openai_completion(FIXTURE_FOR[kind], body, **choice)


def _provider(
    handler: Callable[[httpx2.Request], httpx2.Response],
    kind: ProviderName = "openai",
    model: str | None = None,
    ollama_url: str = OLLAMA_URL,
) -> OpenAICompatProvider:
    base_url = base_url_for(kind, ollama_url)
    model = model or MODEL_FOR[kind]
    return OpenAICompatProvider(
        kind=kind,
        api_key=OPENAI_TEST_KEY,
        model=model,
        base_url=base_url,
        spec=spec_for(kind, model, None),
        client=openai_client(handler, base_url),
    )


def _live_provider(kind: ProviderName = "openai") -> OpenAICompatProvider:
    return OpenAICompatProvider(
        kind=kind,
        api_key=OPENAI_TEST_KEY,
        model=MODEL_FOR[kind],
        base_url=base_url_for(kind, OLLAMA_URL),
        spec=None,
    )


def _sent(kind: ProviderName = "openai") -> dict[str, object]:
    recorder = Recorder(200, _reply(kind))
    provider = _provider(recorder, kind)

    provider.classify(PROMPT, AdAssessment)

    return recorder.sent()


def test_should_send_strict_json_schema_response_format() -> None:
    response_format = _sent()["response_format"]

    assert (response_format["type"], response_format["json_schema"]["strict"]) == (
        "json_schema",
        True,
    )


def test_should_send_openrouter_provider_preferences() -> None:
    sent = _sent("openrouter")

    assert sent["provider"] == {
        "require_parameters": True,
        "data_collection": "deny",
    }


def test_should_send_saved_key_to_openrouter_with_request_timeout(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    recorder = Recorder(200, {"data": {}})
    route_sdk_network(monkeypatch, recorder)
    provider = _live_provider("openrouter")

    provider.check_key()

    request = recorder.requests[-1]
    assert (
        str(request.url),
        request.headers.get("authorization"),
        request.extensions["timeout"],
    ) == (
        "https://openrouter.ai/api/v1/key",
        f"Bearer {OPENAI_TEST_KEY}",
        {"connect": 120, "read": 120, "write": 120, "pool": 120},
    )


def test_should_leave_provider_detail_out_of_error_when_it_contains_the_key() -> None:
    body = {"error": {"message": f"invalid key {OPENAI_TEST_KEY}"}}
    provider = _provider(Recorder(400, body))

    with pytest.raises(ProviderError) as raised:
        provider.classify(PROMPT, AdAssessment)

    assert raised.value.message == "HTTP 400"


def test_should_leave_provider_detail_out_of_auth_error() -> None:
    body = {"error": {"message": MASKED_KEY_MESSAGE, "code": "invalid_api_key"}}
    provider = _provider(Recorder(401, body))

    with pytest.raises(ProviderError) as raised:
        provider.classify(PROMPT, AdAssessment)

    assert raised.value.message == "HTTP 401"


def test_should_leave_provider_detail_out_when_it_contains_the_key() -> None:
    body = {"error": {"message": f"bad key {OPENAI_TEST_KEY}"}}
    provider = _provider(Recorder(400, body))

    check = provider.check_key()

    assert check == KeyCheck(ok=False, message=BAD_REQUEST_CHECK)


@pytest.mark.parametrize(
    ("handler", "message"),
    [
        (lambda request: httpx2.Response(401, json=ERROR_BODY), OLLAMA_REFUSED),
        (refuse_connection, OLLAMA_NOT_RUNNING),
    ],
    ids=["refused", "unreachable"],
)
def test_should_hide_ollama_password_in_key_check(
    handler: Callable[[httpx2.Request], httpx2.Response], message: str
) -> None:
    provider = _provider(handler, "ollama", ollama_url=CREDENTIAL_OLLAMA_URL)

    check = provider.check_key()

    assert check == KeyCheck(ok=False, message=message.format(status=401))


def test_should_leave_provider_detail_out_for_custom_url() -> None:
    body = {"error": {"message": "invalid model id"}}
    provider = _provider(Recorder(400, body), "ollama")

    with pytest.raises(ProviderError) as raised:
        provider.classify(PROMPT, AdAssessment)

    assert raised.value.message == "HTTP 400"


def test_should_leave_provider_detail_out_of_key_check_for_custom_url() -> None:
    body = {"error": {"message": "invalid model id"}}
    provider = OpenAICompatProvider(
        kind="openai",
        api_key=OPENAI_TEST_KEY,
        model=GPT_MINI,
        base_url=ELSEWHERE_URL,
        spec=None,
        client=openai_client(Recorder(400, body), ELSEWHERE_URL),
    )

    check = provider.check_key()

    assert check == KeyCheck(ok=False, message=BAD_REQUEST_CHECK)


@pytest.mark.parametrize("api_key", BLANK_KEYS, ids=BLANK_KEY_IDS)
@pytest.mark.parametrize(
    ("kind", "label"), [("openai", "OpenAI"), ("openrouter", "OpenRouter")]
)
def test_should_refuse_empty_api_key(
    kind: ProviderName, label: str, api_key: str
) -> None:
    with pytest.raises(ValueError, match=f"^{label} needs an API key$"):
        OpenAICompatProvider(
            kind=kind,
            api_key=api_key,
            model=MODEL_FOR[kind],
            base_url=base_url_for(kind, OLLAMA_URL),
            spec=None,
            client=openai_client(Recorder(200, {})),
        )


@pytest.mark.parametrize("api_key", NON_ASCII_KEYS, ids=NON_ASCII_KEY_IDS)
@pytest.mark.parametrize(
    ("kind", "label"), [("openai", "OpenAI"), ("openrouter", "OpenRouter")]
)
def test_should_refuse_non_ascii_api_key(
    kind: ProviderName, label: str, api_key: str
) -> None:
    with pytest.raises(ValueError, match=f"^{label} API key must be printable ASCII$"):
        OpenAICompatProvider(
            kind=kind,
            api_key=api_key,
            model=MODEL_FOR[kind],
            base_url=base_url_for(kind, OLLAMA_URL),
            spec=None,
            client=openai_client(Recorder(200, {})),
        )
