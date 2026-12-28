from __future__ import annotations

import base64
import json
import math
import re
from functools import cache
from pathlib import Path
from typing import Any

import pytest

from jobranger.contract import limits
from jobranger.contract.codec import encode
from jobranger.contract.envelope import EnvelopeData
from jobranger.contract.payload import Chunk, Payload

MESSAGES_DIR = "messages"
MESSAGES_MARKER = Path(MESSAGES_DIR) / "payload.schema.json"


def find_messages(start: Path) -> Path:
    root = next(
        (parent for parent in start.parents if (parent / MESSAGES_MARKER).is_file()),
        None,
    )
    assert root is not None, f"no folder above {start} holds {MESSAGES_MARKER}"
    return root / MESSAGES_DIR


MESSAGES = find_messages(Path(__file__).resolve())
ROOT = MESSAGES.parent
FIXTURES = MESSAGES / "fixtures"
FRONTEND_CONTRACT = ROOT / "frontend" / "src" / "contract"
IGNORABLES = MESSAGES / "unicode" / "default-ignorable-15.0.0.json"
BMP_MAX = 0xFFFF
JOINERS = {0x200C, 0x200D}
NAME_CONTROLS = [(0x0000, 0x001F), (0x007F, 0x009F), (0x2028, 0x2029)]
NAME_SEPARATORS = "/\\\\"
COMPANY_BLANKS = [
    (0x0000, 0x0020),
    (0x007F, 0x00A0),
    (0x1680, 0x1680),
    (0x2000, 0x200A),
    (0x2028, 0x2029),
    (0x202F, 0x202F),
    (0x205F, 0x205F),
    (0x2800, 0x2800),
    (0x3000, 0x3000),
]
IGNORABLE_FIXTURES = [
    ("cv.upload.name", "name", JOINERS),
    ("application.create.company", "company", set()),
]
EXTRA_KEY_FIXTURES = {
    "ads.snapshot.hidden-counts-extra-string.json",
    "ads.snapshot.hidden-counts-extra-masks-sum.json",
}
SIGNALR_INVOCATION = (
    '{{"type":1,"invocationId":"1","target":"Send","arguments":[{}]}}\x1e'
)
MAX_SEQ = 2**32 - 1
CHANNEL = "A" * 43
SID = "A" * 22
WORST_NAME_CHAR = "\U0001f600"
VISIBLE_CHAR = "a"
WORST_URL_CHAR = '"'
WORST_MONEY = 1.2345678901234567e-07
WORST_TIMESTAMP = "2026-10-09T03:00:00.123456789+02:00"
WORST_DAY = "2026-10-09"
WORST_MONTH = "2026-10"
PATTERN_LENGTH = re.compile(r"\{[0-9]+,([0-9]+)\}\$$")
FRONTEND_LIMIT = re.compile(
    r"^export const ([A-Z][A-Z0-9_]*) = ([0-9_]+)$", re.MULTILINE
)


def load(path: Path) -> Any:
    return json.loads(path.read_text(encoding="utf-8"))


def fixtures(*folders: str) -> list[Path]:
    return [
        path
        for folder in folders
        for path in sorted((FIXTURES / folder).glob("*.json"))
    ]


def fixture_id(path: Path) -> str:
    return f"{path.parent.name}/{path.name}"


@cache
def schema(name: str) -> dict[str, Any]:
    loaded: dict[str, Any] = load(MESSAGES / f"{name}.schema.json")
    return loaded


def payload_defs() -> dict[str, Any]:
    defs: dict[str, Any] = schema("payload")["$defs"]
    return defs


def message_names() -> list[str]:
    return [ref["$ref"].rsplit("/", 1)[1] for ref in schema("payload")["oneOf"]]


def command_names() -> list[str]:
    return [
        name for name in message_names() if "id" in payload_defs()[name]["properties"]
    ]


def golden_twin(path: Path) -> Path:
    if path.parent.name == "envelope-invalid":
        return envelope_twin(path)
    stem = path.stem
    while "." in stem:
        stem = stem.rsplit(".", 1)[0]
        twin = FIXTURES / "payload" / f"{stem}.json"
        if twin.exists():
            return twin
    pytest.fail(f"no golden payload fixture is a prefix of {path.name}")


def envelope_twin(path: Path) -> Path:
    twin = FIXTURES / "envelope" / f"{path.stem.split('-', 1)[0]}.json"
    if not twin.exists():
        pytest.fail(f"{path.name} does not start with a golden envelope kind")
    return twin


type Leaf = tuple[str | int, ...]


def changed_leaves(golden: object, other: object, prefix: Leaf = ()) -> list[Leaf]:
    if isinstance(golden, dict) and isinstance(other, dict):
        return _changed_keys(golden, other, prefix)
    if isinstance(golden, list) and isinstance(other, list):
        return _changed_items(golden, other, prefix)
    if golden == other and type(golden) is type(other):
        return []
    return [prefix]


def _changed_keys(
    golden: dict[str, object], other: dict[str, object], prefix: Leaf
) -> list[Leaf]:
    leaves: list[Leaf] = []
    for key in golden.keys() | other.keys():
        if key in golden and key in other:
            leaves += changed_leaves(golden[key], other[key], (*prefix, key))
        else:
            leaves.append((*prefix, key))
    return leaves


def _changed_items(
    golden: list[object], other: list[object], prefix: Leaf
) -> list[Leaf]:
    if len(golden) != len(other):
        return [prefix]
    return [
        leaf
        for index, (left, right) in enumerate(zip(golden, other, strict=True))
        for leaf in changed_leaves(left, right, (*prefix, index))
    ]


type CodeRange = tuple[int, int]


def ignorable_ranges() -> list[CodeRange]:
    return [(int(start, 16), int(end, 16)) for start, end in load(IGNORABLES)["ranges"]]


def merged_ranges(ranges: list[CodeRange], allowed: set[int]) -> list[CodeRange]:
    points = sorted(
        {point for start, end in ranges for point in range(start, end + 1)} - allowed
    )
    merged: list[CodeRange] = []
    for point in points:
        if merged and merged[-1][1] == point - 1:
            merged[-1] = (merged[-1][0], point)
        else:
            merged.append((point, point))
    return merged


def class_item(point: int) -> str:
    return f"\\u{point:04x}" if point <= BMP_MAX else chr(point)


def char_class(ranges: list[CodeRange]) -> str:
    return "".join(
        class_item(start) if start == end else f"{class_item(start)}-{class_item(end)}"
        for start, end in ranges
    )


def holds_point(text: str, bounds: CodeRange) -> bool:
    return any(bounds[0] <= ord(char) <= bounds[1] for char in text)


def range_tag(start: int, end: int) -> str:
    return f"u{start:04x}" if start == end else f"u{start:04x}-u{end:04x}"


def frame_bytes(plaintext_bytes: int) -> int:
    ciphertext = base64.urlsafe_b64encode(bytes(plaintext_bytes + limits.GCM_TAG_BYTES))
    envelope = EnvelopeData(
        v=1,
        channel=CHANNEL,
        sid=SID,
        seq=MAX_SEQ,
        kind="data",
        ciphertext=ciphertext.decode("ascii").rstrip("="),
    )
    frame = SIGNALR_INVOCATION.format(encode(envelope).decode("utf-8"))
    return len(frame.encode("utf-8"))


def non_null(node: dict[str, Any]) -> dict[str, Any]:
    branch: dict[str, Any] = next(
        item for item in node["anyOf"] if item != {"type": "null"}
    )
    return branch


def ref_name(node: dict[str, Any]) -> str | None:
    if "anyOf" in node:
        return ref_name(non_null(node))
    if "$ref" in node:
        name: str = node["$ref"].rsplit("/", 1)[1]
        return name
    return None


def resolve(node: dict[str, Any]) -> dict[str, Any]:
    if "anyOf" in node:
        return resolve(non_null(node))
    if "$ref" in node:
        siblings = {key: value for key, value in node.items() if key != "$ref"}
        return {**resolve(payload_defs()[ref_name(node) or ""]), **siblings}
    return node


def worst_string(
    name: str | None, node: dict[str, Any], filler: str, index: int
) -> str:
    size = node.get("maxLength", 0)
    special = {
        "MessageId": f"00000000-0000-4000-8000-{index:012d}",
        "Timestamp": WORST_TIMESTAMP,
        "Day": WORST_DAY,
        "ClockTime": f"{index:02d}:00",
        "Url": "https://" + WORST_URL_CHAR * (size - len("https://")),
        "Email": "a" * (size - len("@a.bc")) + "@a.bc",
        "FileName": WORST_NAME_CHAR * (size - len(".pdf")) + ".pdf",
        "DocId": ("doc_" + "a" * size)[:size],
        "Base64Data": "A" * (size - size % 4),
    }
    if name in special:
        return special[name]
    pattern = node.get("pattern", "")
    if pattern.startswith("^[0-9]{4}"):
        return WORST_MONTH
    bounded = PATTERN_LENGTH.search(pattern)
    if bounded:
        return WORST_URL_CHAR * int(bounded.group(1))
    assert "maxLength" in node, f"unbounded string {node}"
    if pattern and not re.search(pattern, filler):
        return VISIBLE_CHAR + filler * (size - 1)
    return filler * size


def worst_scalar(
    name: str | None, node: dict[str, Any], filler: str, index: int
) -> object:
    if "const" in node:
        return node["const"]
    if "enum" in node:
        return max(node["enum"], key=len)
    kind = node.get("type")
    if kind == "string":
        return worst_string(name, node, filler, index)
    if kind == "integer":
        return node["maximum"]
    if kind == "number":
        return WORST_MONEY
    assert kind == "boolean", f"unhandled schema {node}"
    return False


def worst_array(node: dict[str, Any], filler: str) -> list[object]:
    items = node["items"]
    item_node = resolve(items)
    if node.get("uniqueItems") and "enum" in item_node:
        return list(item_node["enum"])
    assert "maxItems" in node, f"unbounded array {node}"
    return [worst_case(items, filler, position) for position in range(node["maxItems"])]


def worst_case(node: dict[str, Any], filler: str, index: int = 0) -> object:
    resolved = resolve(node)
    if "const" in resolved or "enum" in resolved:
        return worst_scalar(ref_name(node), resolved, filler, index)
    if resolved.get("type") == "object":
        return {
            key: worst_case(value, filler, index)
            for key, value in resolved.get("properties", {}).items()
        }
    if resolved.get("type") == "array":
        return worst_array(resolved, filler)
    return worst_scalar(ref_name(node), resolved, filler, index)


@pytest.mark.parametrize(
    "path",
    [
        path
        for path in fixtures("envelope-invalid", "payload-invalid")
        if path.name not in EXTRA_KEY_FIXTURES
    ],
    ids=fixture_id,
)
def test_should_change_one_leaf_of_golden_twin(path: Path) -> None:
    leaves = changed_leaves(load(golden_twin(path)), load(path))

    assert len(leaves) == 1, leaves


def test_should_have_one_golden_per_payload_type() -> None:
    schema_types = {
        payload_defs()[name]["properties"]["type"]["const"] for name in message_names()
    }

    golden_types = {load(path)["type"] for path in fixtures("payload")}

    assert golden_types == schema_types


@pytest.mark.parametrize("name", message_names())
def test_should_fit_worst_case_message_in_chunk_limit(name: str) -> None:
    message = Payload.model_validate(worst_case(payload_defs()[name], "\u0001"))

    chunks = math.ceil(len(encode(message)) / limits.CHUNK_DATA_MAX_BYTES)

    assert chunks <= limits.CHUNK_MAX_COUNT


def test_should_fit_largest_chunk_in_one_frame() -> None:
    chunk = Chunk(
        type="chunk",
        v=1,
        chunk_id="00000000-0000-4000-8000-000000000001",
        index=limits.CHUNK_MAX_COUNT - 1,
        count=limits.CHUNK_MAX_COUNT,
        data=base64.b64encode(bytes(limits.CHUNK_DATA_MAX_BYTES)).decode("ascii"),
    )

    size = frame_bytes(len(encode(chunk)))

    assert size <= limits.FRAME_MAX_BYTES


def test_should_fit_largest_single_payload_in_one_frame() -> None:
    size = frame_bytes(limits.CHUNK_THRESHOLD_BYTES)

    assert size <= limits.FRAME_MAX_BYTES


def test_should_match_frontend_limits_with_cli_limits() -> None:
    text = (FRONTEND_CONTRACT / "messageLimits.ts").read_text(encoding="utf-8")
    cli = {
        name: value
        for name, value in vars(limits).items()
        if name.isupper() and type(value) is int
    }

    frontend = {name: int(value) for name, value in FRONTEND_LIMIT.findall(text)}

    assert frontend == cli


def test_should_build_file_name_class_from_default_ignorables() -> None:
    ranges = merged_ranges(NAME_CONTROLS + ignorable_ranges(), JOINERS)

    expected = f"[{char_class(ranges)}{NAME_SEPARATORS}]"

    assert payload_defs()["FileName"]["not"]["pattern"] == expected


def test_should_build_company_class_from_default_ignorables() -> None:
    ranges = merged_ranges(COMPANY_BLANKS + ignorable_ranges(), set())

    expected = f"[^{char_class(ranges)}]"

    company = payload_defs()["ApplicationCreate"]["properties"]["company"]
    assert company["pattern"] == expected


@pytest.mark.parametrize(("prefix", "field", "allowed"), IGNORABLE_FIXTURES)
def test_should_have_one_fixture_per_ignorable_range(
    prefix: str, field: str, allowed: set[int]
) -> None:
    expected = {
        f"{prefix}-ignorable-{range_tag(start, end)}.json": (start, end)
        for start, end in merged_ranges(ignorable_ranges(), allowed)
    }

    found = {
        path.name: next(
            (
                bounds
                for bounds in expected.values()
                if holds_point(load(path)[field], bounds)
            ),
            None,
        )
        for path in (FIXTURES / "payload-invalid").glob(f"{prefix}-ignorable-*.json")
    }

    assert found == expected


def test_should_have_golden_snapshot_with_partial_hidden_list() -> None:
    truncated = [
        path.name
        for path in (FIXTURES / "payload").glob("ads.snapshot*.json")
        if len(load(path)["hidden"]) < load(path)["hidden_total"]
    ]

    assert truncated != []


def test_should_require_count_for_every_hidden_kind() -> None:
    counts = payload_defs()["AdsSnapshot"]["properties"]["hidden_counts"]

    assert sorted(resolve(counts)["required"]) == sorted(
        payload_defs()["HiddenKind"]["enum"]
    )


@pytest.mark.parametrize("name", command_names())
def test_should_require_id_on_every_command(name: str) -> None:
    assert "id" in payload_defs()[name]["required"]


def test_should_type_reply_ref_like_command_id() -> None:
    defs = payload_defs()
    replies = [name for name in message_names() if "ref" in defs[name]["properties"]]

    command_ids = {ref_name(defs[name]["properties"]["id"]) for name in command_names()}
    reply_refs = {ref_name(defs[name]["properties"]["ref"]) for name in replies}

    assert command_ids == reply_refs
