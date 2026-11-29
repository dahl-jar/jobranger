from __future__ import annotations

import threading
from pathlib import Path

import pytest

from jobranger import paths


@pytest.fixture(autouse=True)
def clear_path_env(monkeypatch: pytest.MonkeyPatch) -> None:
    for name in (
        "JOBRANGER_CONFIG_DIR",
        "JOBRANGER_DATA_DIR",
        "JOBRANGER_STATE_DIR",
        "XDG_CONFIG_HOME",
        "XDG_DATA_HOME",
    ):
        monkeypatch.delenv(name, raising=False)


def test_should_keep_file_whole_when_written_concurrently(tmp_path: Path) -> None:
    target = tmp_path / "config.yaml"
    texts = [f"writer-{index}" * 512 for index in range(4)]
    errors: list[OSError] = []

    def write_repeatedly(text: str) -> None:
        try:
            for _ in range(100):
                paths.write_private(target, text)
        except OSError as error:
            errors.append(error)

    threads = [
        threading.Thread(target=write_repeatedly, args=(text,)) for text in texts
    ]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()

    assert (errors, target.read_text() in texts) == ([], True)
    assert [entry.name for entry in tmp_path.iterdir()] == ["config.yaml"]


def test_should_remove_temp_file_when_replace_fails(tmp_path: Path) -> None:
    target = tmp_path / "config.yaml"
    (target / "occupied").mkdir(parents=True)

    with pytest.raises(OSError, match="config.yaml"):
        paths.write_private(target, "text")

    assert [entry.name for entry in tmp_path.iterdir()] == ["config.yaml"]
