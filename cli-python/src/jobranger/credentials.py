from __future__ import annotations

import logging
from contextlib import contextmanager
from typing import TYPE_CHECKING, Literal

import keyring
from keyring.errors import KeyringError, NoKeyringError

from jobranger import paths

if TYPE_CHECKING:
    from collections.abc import Iterator
    from pathlib import Path

logger = logging.getLogger(__name__)

KEYRING_SERVICE = "jobranger"
SECRETS_FILE_NAME = "secrets.json"

type SecretStore = Literal["keyring", "file"]


class CredentialsUnavailableError(Exception):
    pass


class CredentialsFileError(Exception):
    pass


class KeyringMissingError(CredentialsUnavailableError):
    pass


def read_secret_from(store: SecretStore, name: str) -> str | None:
    if store == "file":
        return _read_file(secrets_path()).get(name)
    try:
        return keyring.get_password(KEYRING_SERVICE, name)
    except NoKeyringError as error:
        raise KeyringMissingError(
            f"keyring backend is missing store=keyring name={name}"
        ) from error
    except KeyringError as error:
        raise _unavailable(name, error) from error


def set_secret(name: str, value: str) -> SecretStore:
    with _secrets_file_errors(), paths.locked(secrets_path()):
        path = secrets_path()
        stored = _read_file(path)
        try:
            keyring.set_password(KEYRING_SERVICE, name, value)
        except NoKeyringError:
            paths.write_json_object(path, {**stored, name: value})
            return "file"
        except KeyringError as error:
            raise _unavailable(name, error) from error
        _remove_from_file(path, stored, name)
        return "keyring"


@contextmanager
def _secrets_file_errors() -> Iterator[None]:
    try:
        yield
    except paths.PrivateFileError as error:
        raise CredentialsFileError(str(error)) from error


def _remove_from_file(path: Path, stored: dict[str, str], name: str) -> None:
    if name in stored:
        paths.write_json_object(
            path, {key: value for key, value in stored.items() if key != name}
        )


def secrets_path() -> Path:
    return paths.config_dir() / SECRETS_FILE_NAME


def _read_file(path: Path) -> dict[str, str]:
    with _secrets_file_errors():
        return paths.read_json_object(path) or {}


def _unavailable(name: str, error: KeyringError) -> CredentialsUnavailableError:
    return CredentialsUnavailableError(
        f"keyring is present but failed name={name} error={type(error).__name__}"
    )
