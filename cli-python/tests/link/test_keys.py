from __future__ import annotations

import json
import logging
import stat
from typing import TYPE_CHECKING

import pytest

from jobranger import credentials
from jobranger.link import keys

if TYPE_CHECKING:
    from pathlib import Path

    from factories import MemoryKeyring

OWNER_READ_WRITE = 0o600


def _public_bytes(link_keys: keys.LinkKeys) -> tuple[bytes, bytes]:
    return (
        link_keys.signing.public_key().public_bytes_raw(),
        link_keys.agreement.public_key().public_bytes_raw(),
    )


@pytest.mark.usefixtures("no_keyring")
def test_should_keep_keys_in_0600_file_without_keyring(config_dir: Path) -> None:
    created = keys.load_or_create_keys()

    loaded = keys.load_or_create_keys()

    secrets_file = config_dir / credentials.SECRETS_FILE_NAME
    assert _public_bytes(loaded) == _public_bytes(created)
    assert stat.S_IMODE(secrets_file.stat().st_mode) == OWNER_READ_WRITE


def _stored_keys(memory_keyring: MemoryKeyring) -> list[str]:
    stored = memory_keyring.passwords[
        (credentials.KEYRING_SERVICE, keys.LINK_KEYS_NAME)
    ]
    return list(json.loads(stored).values())


def test_should_log_key_creation_without_key_material(
    memory_keyring: MemoryKeyring, caplog: pytest.LogCaptureFixture
) -> None:
    caplog.set_level(logging.DEBUG)

    keys.load_or_create_keys()

    private_keys = _stored_keys(memory_keyring)
    events = [record.getMessage() for record in caplog.records]
    assert (events, any(key in caplog.text for key in private_keys)) == (
        ["link.keys.created"],
        False,
    )


def test_should_log_rotation_without_key_material(
    memory_keyring: MemoryKeyring, caplog: pytest.LogCaptureFixture
) -> None:
    keys.load_or_create_keys()
    caplog.set_level(logging.DEBUG)

    keys.rotate_keys()

    private_keys = _stored_keys(memory_keyring)
    events = [record.getMessage() for record in caplog.records]
    assert (events, any(key in caplog.text for key in private_keys)) == (
        ["link.keys.rotated"],
        False,
    )
