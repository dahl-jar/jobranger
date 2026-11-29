from __future__ import annotations

from typing import TYPE_CHECKING, Literal

import httpx
import pytest
from factories import (
    ANTHROPIC_TEST_KEY,
    CREDENTIAL_OLLAMA_URL,
    MASKED_KEY_MESSAGE,
    OLLAMA_PASSWORD,
    OLLAMA_URL,
    OPENAI_TEST_KEY,
    Recorder,
    anthropic_client,
    openai_client,
    redirect_sdk_env,
    traceback_text,
)

from jobranger.providers import models as model_listing
from jobranger.providers.base import (
    REQUEST_TIMEOUT_SECONDS,
    SDK_MAX_RETRIES,
    ProviderError,
    ProviderErrorKind,
)
from jobranger.providers.models import list_models, sdk_client

if TYPE_CHECKING:
    from collections.abc import Callable

    import anthropic
    import openai

    from jobranger.providers.base import ProviderName

ANTHROPIC_MODELS = {
    "data": [
        {
            "type": "model",
            "id": "claude-future-9",
            "display_name": "Claude Future 9",
            "created_at": "2026-09-01T00:00:00Z",
            "lifecycle": "active",
        },
        {
            "type": "model",
            "id": "claude-sonnet-5-5",
            "display_name": "Claude Sonnet 5.5",
            "created_at": "2026-06-01T00:00:00Z",
            "lifecycle": "active",
        },
        {
            "type": "model",
            "id": "claude-haiku-5-5",
            "display_name": "Claude Haiku 5.5",
            "created_at": "2026-06-01T00:00:00Z",
            "lifecycle": "active",
        },
    ],
    "has_more": False,
    "first_id": "claude-future-9",
    "last_id": "claude-haiku-5-5",
}
OPENAI_MODEL_IDS = (
    "gpt-4.1",
    "gpt-4o-audio-preview",
    "gpt-realtime",
    "gpt-4o-transcribe",
    "gpt-4o-mini-tts",
    "gpt-image-1",
    "gpt-4o-search-preview",
    "dall-e-3",
    "text-embedding-3-small",
    "gpt-5-mini",
)
OPENAI_MODELS = {
    "object": "list",
    "data": [
        {"id": model_id, "object": "model", "created": 1, "owned_by": "openai"}
        for model_id in OPENAI_MODEL_IDS
    ],
}
AUTH_ERROR_BODY = {
    "error": {"type": "authentication_error", "message": MASKED_KEY_MESSAGE}
}
KEY_FOR = {"anthropic": ANTHROPIC_TEST_KEY, "openai": OPENAI_TEST_KEY}


@pytest.fixture(autouse=True)
def offline_sdk(monkeypatch: pytest.MonkeyPatch) -> None:
    def fail(provider: str, key: str) -> None:
        raise AssertionError(provider)

    monkeypatch.setattr(model_listing, "sdk_client", fail)


def _http(handler: Callable[[httpx.Request], httpx.Response]) -> httpx.Client:
    return httpx.Client(transport=httpx.MockTransport(handler))


def _unused_http() -> httpx.Client:
    def fail(request: httpx.Request) -> httpx.Response:
        raise AssertionError(request.url)

    return _http(fail)


def _refuse(request: httpx.Request) -> httpx.Response:
    raise httpx.ConnectError("refused", request=request)


@pytest.mark.parametrize(
    ("ollama_url", "handler"),
    [
        (CREDENTIAL_OLLAMA_URL, _refuse),
        (CREDENTIAL_OLLAMA_URL, lambda request: httpx.Response(503)),
        (CREDENTIAL_OLLAMA_URL, lambda request: httpx.Response(401)),
        (CREDENTIAL_OLLAMA_URL, lambda request: httpx.Response(200, text="{}")),
        (f"http://user:{OLLAMA_PASSWORD}@[::1", _refuse),
    ],
    ids=["unreachable", "server error", "refused", "not tags", "invalid url"],
)
def test_should_hide_ollama_password_when_listing_fails(
    ollama_url: str, handler: Callable[[httpx.Request], httpx.Response]
) -> None:
    with pytest.raises(ProviderError) as caught:
        list_models("ollama", None, ollama_url, _http(handler))

    assert OLLAMA_PASSWORD not in traceback_text(caught.value)


@pytest.mark.parametrize(
    ("provider", "client_for"),
    [("anthropic", anthropic_client), ("openai", openai_client)],
)
def test_should_raise_auth_error_when_key_is_rejected_while_listing(
    provider: ProviderName,
    client_for: Callable[[Recorder], anthropic.Anthropic | openai.OpenAI],
) -> None:
    client = client_for(Recorder(401, AUTH_ERROR_BODY))

    with pytest.raises(ProviderError) as caught:
        list_models(provider, KEY_FOR[provider], OLLAMA_URL, _unused_http(), client)

    assert (caught.value.kind, caught.value.message) == (
        ProviderErrorKind.auth,
        "HTTP 401",
    )


@pytest.mark.parametrize(
    ("provider", "client_for", "body", "label"),
    [
        ("anthropic", anthropic_client, ANTHROPIC_MODELS, "Anthropic"),
        ("openai", openai_client, OPENAI_MODELS, "OpenAI"),
    ],
)
def test_should_refuse_non_ascii_key_without_listing(
    provider: ProviderName,
    client_for: Callable[[Recorder], anthropic.Anthropic | openai.OpenAI],
    body: object,
    label: str,
) -> None:
    recorder = Recorder(200, body)

    with pytest.raises(ProviderError) as caught:
        list_models(
            provider, "fake\u200bkey", OLLAMA_URL, _unused_http(), client_for(recorder)
        )

    assert (caught.value.kind, caught.value.message, recorder.requests) == (
        ProviderErrorKind.auth,
        f"{label} API key must be printable ASCII",
        [],
    )


@pytest.mark.parametrize(
    ("provider", "client_for", "key"),
    [
        ("anthropic", anthropic_client, ANTHROPIC_TEST_KEY),
        ("openai", openai_client, OPENAI_TEST_KEY),
    ],
)
def test_should_leave_provider_detail_out_of_listing_error_with_the_key(
    provider: ProviderName,
    client_for: Callable[[Recorder], anthropic.Anthropic | openai.OpenAI],
    key: str,
) -> None:
    body = {"error": {"type": "invalid_request_error", "message": f"bad {key}"}}
    client = client_for(Recorder(400, body))

    with pytest.raises(ProviderError) as caught:
        list_models(provider, key, OLLAMA_URL, _unused_http(), client)

    assert key not in traceback_text(caught.value)


def test_should_build_listing_client_from_trimmed_key(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    built: list[tuple[str, str]] = []

    def build(provider: str, key: str) -> anthropic.Anthropic:
        built.append((provider, key))
        return anthropic_client(Recorder(200, ANTHROPIC_MODELS))

    monkeypatch.setattr(model_listing, "sdk_client", build)

    list_models("anthropic", f" {ANTHROPIC_TEST_KEY}\n", OLLAMA_URL, _unused_http())

    assert built == [("anthropic", ANTHROPIC_TEST_KEY)]


@pytest.mark.parametrize(
    ("provider", "status"),
    [("openrouter", 401), ("openrouter", 403), ("ollama", 401), ("ollama", 403)],
)
def test_should_name_only_status_when_listing_auth_fails(
    provider: ProviderName, status: int
) -> None:
    http = _http(lambda request: httpx.Response(status))

    with pytest.raises(ProviderError) as caught:
        list_models(provider, None, OLLAMA_URL, http)

    assert (caught.value.kind, caught.value.message) == (
        ProviderErrorKind.auth,
        f"HTTP {status}",
    )


@pytest.mark.parametrize(
    ("provider", "base_url"),
    [
        ("anthropic", "https://api.anthropic.com"),
        ("openai", "https://api.openai.com/v1/"),
    ],
)
def test_should_build_listing_client_for_official_url_when_base_url_env_is_set(
    provider: Literal["anthropic", "openai"],
    base_url: str,
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    redirect_sdk_env(monkeypatch)

    client = sdk_client(provider, OPENAI_TEST_KEY)

    assert (
        client.api_key,
        client.max_retries,
        client.timeout,
        str(client.base_url),
    ) == (OPENAI_TEST_KEY, SDK_MAX_RETRIES, REQUEST_TIMEOUT_SECONDS, base_url)
