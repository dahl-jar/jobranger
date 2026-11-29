from __future__ import annotations

import stat
from typing import TYPE_CHECKING

import pytest
from factories import OLLAMA_PASSWORD, traceback_text
from mail_fakes import SMTP_PASSWORD
from pydantic import BaseModel, ValidationError

from jobranger.settings import (
    DEFAULT_OLLAMA_URL,
    AppConfig,
    ConfigInvalidError,
    EmailConfig,
    Limits,
    ModelConfig,
    NotifyConfig,
    PriceOverride,
    ProfileRef,
    ScheduleConfig,
    SourcesConfig,
    Targets,
    default_config,
    load_config,
    save_config,
)

if TYPE_CHECKING:
    from pathlib import Path

OWNER_READ_WRITE = 0o600
OWNER_ONLY_DIR = 0o700
CREDENTIAL_SMTP_URLS = [
    f"smtp://user:{SMTP_PASSWORD}@smtp.example.test",
    f"smtp://user:Qa/{SMTP_PASSWORD}#x@smtp.example.test:587",
    f"smtp://user:Qa?{SMTP_PASSWORD}@smtp.example.test",
    f"smtp:/user:{SMTP_PASSWORD}@smtp.example.test",
    f"smtps://user:Qa/{SMTP_PASSWORD}@smtp.example.test",
    f"SMTP://user:Qa/{SMTP_PASSWORD}@smtp.example.test",
]
CREDENTIAL_SMTP_IDS = [
    "plain",
    "slash and hash",
    "question mark",
    "single slash",
    "smtps",
    "upper-case scheme",
]


@pytest.fixture
def config_path(tmp_path: Path) -> Path:
    path = tmp_path / "config.yaml"
    save_config(path, default_config())
    return path


def test_should_write_config_with_owner_only_permissions(config_path: Path) -> None:
    assert stat.S_IMODE(config_path.stat().st_mode) == OWNER_READ_WRITE


@pytest.mark.parametrize(
    "fields",
    [
        {"monthly_limit_usd": -1},
        {"price": {"input_per_mtok": -1, "output_per_mtok": 10}},
        {"price": {"input_per_mtok": 2, "output_per_mtok": -1}},
    ],
)
def test_should_reject_negative_model_amount(fields: dict[str, object]) -> None:
    with pytest.raises(ValidationError, match="greater than or equal to 0"):
        ModelConfig.model_validate(fields)


@pytest.mark.parametrize("value", [".nan", "1e303"])
@pytest.mark.parametrize(
    ("block", "location"),
    [
        ("  monthly_limit_usd: {value}\n", "model.monthly_limit_usd"),
        (
            "  price:\n    input_per_mtok: {value}\n    output_per_mtok: 1\n",
            "model.price.input_per_mtok",
        ),
        (
            "  price:\n    input_per_mtok: 1\n    output_per_mtok: {value}\n",
            "model.price.output_per_mtok",
        ),
    ],
)
def test_should_reject_non_finite_or_huge_model_amount(
    config_path: Path, value: str, block: str, location: str
) -> None:
    key = block.split(":", maxsplit=1)[0]
    text = config_path.read_text().replace(f"{key}:\n", block.format(value=value))
    config_path.write_text(text)

    with pytest.raises(ConfigInvalidError) as raised:
        load_config(config_path)

    assert any(error.startswith(location) for error in raised.value.errors)


def test_should_hide_ollama_password_when_config_fails_to_load(
    config_path: Path,
) -> None:
    url = f"http://user:{OLLAMA_PASSWORD}@[::1"
    config_path.write_text(config_path.read_text().replace(DEFAULT_OLLAMA_URL, url))

    with pytest.raises(ConfigInvalidError) as raised:
        load_config(config_path)

    assert OLLAMA_PASSWORD not in traceback_text(raised.value)


@pytest.mark.parametrize("url", CREDENTIAL_SMTP_URLS, ids=CREDENTIAL_SMTP_IDS)
def test_should_hide_smtp_password_when_config_fails_to_load(
    config_path: Path, url: str
) -> None:
    config_path.write_text(
        config_path.read_text().replace("    smtp_url:\n", f'    smtp_url: "{url}"\n')
    )

    with pytest.raises(ConfigInvalidError) as raised:
        load_config(config_path)

    assert SMTP_PASSWORD not in traceback_text(raised.value)


@pytest.mark.parametrize("url", CREDENTIAL_SMTP_URLS, ids=CREDENTIAL_SMTP_IDS)
def test_should_hide_smtp_password_in_validation_error(url: str) -> None:
    with pytest.raises(ValidationError) as raised:
        EmailConfig(smtp_url=url)

    assert SMTP_PASSWORD not in str(raised.value)


@pytest.mark.parametrize(
    "model",
    [
        Limits,
        Targets,
        SourcesConfig,
        ScheduleConfig,
        PriceOverride,
        ModelConfig,
        EmailConfig,
        NotifyConfig,
        ProfileRef,
        AppConfig,
    ],
)
def test_should_leave_input_out_of_validation_error(model: type[BaseModel]) -> None:
    with pytest.raises(ValidationError) as raised:
        model.model_validate({"unknown": SMTP_PASSWORD})

    assert SMTP_PASSWORD not in str(raised.value)


def test_should_hide_ollama_password_in_validation_error() -> None:
    with pytest.raises(ValidationError) as raised:
        ModelConfig(ollama_url=f"http://user:Qa/{OLLAMA_PASSWORD}#x@[::1")

    assert OLLAMA_PASSWORD not in str(raised.value)


def test_should_create_private_parent_dirs_when_saving(tmp_path: Path) -> None:
    path = tmp_path / "nested" / "jobranger" / "config.yaml"

    save_config(path, default_config())

    assert stat.S_IMODE(path.parent.stat().st_mode) == OWNER_ONLY_DIR


@pytest.mark.parametrize(
    "url",
    [
        "http://smtp.example.test",
        "smtp://",
        "smtp://user:secret@smtp.example.test",
        "smtp://smtp.example.test/inbox",
        "smtp://smtp.example.test?tls=off",
        "smtp://smtp.example.test#top",
        "smtp://smtp.example.test:99999",
    ],
    ids=["http", "no host", "password", "path", "query", "fragment", "bad port"],
)
def test_should_reject_invalid_smtp_url(url: str) -> None:
    with pytest.raises(ValidationError, match="smtp_url"):
        EmailConfig(smtp_url=url)
