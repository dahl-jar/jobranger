from __future__ import annotations

import tempfile
from pathlib import Path
from typing import TYPE_CHECKING

import fake_cv_workers
import pytest
from cv_samples import (
    CV_FIXTURES,
    CV_PDF,
)

from jobranger import cv

if TYPE_CHECKING:
    from collections.abc import Callable

CV_MARKDOWN = CV_FIXTURES / "cv_user.md"
WRITABLE_DIR_VARIABLES = ("HOME", "TMPDIR", "TEMP", "TMP")


def _reason(read: Callable[[], str]) -> str | None:
    try:
        read()
    except cv.CvUnreadableError as error:
        return error.reason
    return None


def test_should_block_file_writes_in_worker(
    monkeypatch: pytest.MonkeyPatch, tmp_path: Path
) -> None:
    leaked = tmp_path / fake_cv_workers.LEAKED_FILE
    monkeypatch.setattr(
        cv, "WORKER_COMMAND", fake_cv_workers.command("write_file", str(leaked))
    )
    data = CV_PDF.read_bytes()

    reason = _reason(lambda: cv.text_from_upload("cv.pdf", data))

    assert reason == "unreadable"
    assert leaked.read_bytes() == b""


@pytest.mark.parametrize(
    ("name", "content"),
    [("notes.md", CV_MARKDOWN.read_bytes), ("cv.pdf", CV_PDF.read_bytes)],
)
def test_should_extract_upload_without_writing_to_disk(
    monkeypatch: pytest.MonkeyPatch,
    tmp_path: Path,
    name: str,
    content: Callable[[], bytes],
) -> None:
    data = content()
    for variable in WRITABLE_DIR_VARIABLES:
        monkeypatch.setenv(variable, str(tmp_path))
    monkeypatch.setattr(tempfile, "tempdir", None)
    monkeypatch.chdir(tmp_path)

    cv.text_from_upload(name, data)

    assert list(tmp_path.iterdir()) == []
