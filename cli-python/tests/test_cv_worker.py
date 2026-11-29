from __future__ import annotations

import json
import os

import fake_cv_workers
import pytest

from jobranger import child_process

REPLY_TIMEOUT_SECONDS = 30
SENTINEL_VARIABLE = "JOBRANGER_SENTINEL"
SYSTEM_ROOT_VARIABLE = "SYSTEMROOT"
FAKE_SYSTEM_ROOT = "C:\\Windows"


def test_should_pass_only_system_root_to_worker(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.setenv(SENTINEL_VARIABLE, "secret")
    monkeypatch.setenv(SYSTEM_ROOT_VARIABLE, FAKE_SYSTEM_ROOT)

    result = child_process.run_child(
        fake_cv_workers.command("environment"), b"", REPLY_TIMEOUT_SECONDS
    )

    environment = json.loads(result.stdout)
    assert environment.get(SYSTEM_ROOT_VARIABLE) == FAKE_SYSTEM_ROOT
    assert SENTINEL_VARIABLE not in environment


@pytest.mark.skipif(os.geteuid() == 0, reason="root ignores directory permissions")
def test_should_deny_worker_writes_in_its_directory() -> None:
    result = child_process.run_child(
        fake_cv_workers.command("write_cwd"), b"", REPLY_TIMEOUT_SECONDS
    )

    assert json.loads(result.stdout)["denied"] == ["mkdir", "create"]
