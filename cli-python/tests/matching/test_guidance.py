from __future__ import annotations

import stat
from typing import TYPE_CHECKING

import pytest
from factories import GUIDANCE

from jobranger.matching.guidance import (
    reset_guidance,
    save_guidance,
)

if TYPE_CHECKING:
    from pathlib import Path


@pytest.fixture
def path(tmp_path: Path) -> Path:
    return tmp_path / "config" / "guidance.md"


@pytest.mark.parametrize(
    "write",
    [lambda target: save_guidance(target, GUIDANCE), reset_guidance],
    ids=["save", "reset"],
)
def test_should_write_guidance_file_private(path: Path, write) -> None:
    path.parent.mkdir(parents=True)

    write(path)

    assert stat.S_IMODE(path.stat().st_mode) == 0o600
