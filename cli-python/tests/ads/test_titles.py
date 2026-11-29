from __future__ import annotations

from jobranger.ads.titles import title_level


def test_should_not_label_trainee_title_senior() -> None:
    assert title_level("Experienced trainee") is None
    assert title_level("Lead Backend Engineer") == "lead"
    assert title_level("Seniorutvikler") == "senior"
