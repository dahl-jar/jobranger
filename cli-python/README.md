# cli-python

Commands run from this folder.

Needs Python 3.12+ and uv.

```bash
uv sync --locked
uv run ruff check
uv run ruff format --check
uv run mypy
uv run pytest
uv run python scripts/mutate.py
```

The default matching prompt is `PROMPT_HEADER` and `BASE_RULES` in `src/jobranger/matching/prompt.py`. Any prompt change also changes the assessment version, and every stored ad is checked again on the next run.

After a prompt change, re-record the model replies in `../messages/fixtures/cli/matching/matching_replies.json` that the C# CLI tests and `../dotnet/cli/scripts/golden/matching.py` read. The script makes one model call per case in `../messages/fixtures/cli/matching/matching_cases.json`.

```bash
uv run python scripts/record_matching_replies.py claude -p --model claude-sonnet-5-5 --output-format json --tools ""
```
