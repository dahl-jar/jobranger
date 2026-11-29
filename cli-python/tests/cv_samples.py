from __future__ import annotations

import io
import zipfile
from typing import TYPE_CHECKING

from factories import FIXTURES

if TYPE_CHECKING:
    from collections.abc import Sequence

CV_FIXTURES = FIXTURES / "cv"
CV_PDF = CV_FIXTURES / "cv_user.pdf"
PDF_FONT = b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"
FIRST_STREAM_NUMBER = 4
DOCUMENT_MEMBER = "word/document.xml"
WORD_NAMESPACES = (
    'xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" '
    'xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" '
    'xmlns:v="urn:schemas-microsoft-com:vml" '
    'xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"'
)


def _references(first: int, count: int) -> list[bytes]:
    return [b"%d 0 R" % (first + index) for index in range(count)]


def _pdf_file(streams: Sequence[bytes], page_contents: Sequence[bytes]) -> bytes:
    page_count = len(page_contents)
    kids = b" ".join(_references(FIRST_STREAM_NUMBER + len(streams), page_count))
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Kids [%b] /Count %d >>" % (kids, page_count),
        PDF_FONT,
        *streams,
    ]
    objects += [
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] "
        b"/Resources << /Font << /F1 3 0 R >> >> /Contents %b >>" % contents
        for contents in page_contents
    ]
    out = io.BytesIO()
    out.write(b"%PDF-1.7\n")
    offsets = []
    for number, body in enumerate(objects, 1):
        offsets.append(out.tell())
        out.write(b"%d 0 obj\n%b\nendobj\n" % (number, body))
    xref = out.tell()
    out.write(b"xref\n0 %d\n0000000000 65535 f \n" % (len(objects) + 1))
    for offset in offsets:
        out.write(b"%010d 00000 n \n" % offset)
    out.write(
        b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n"
        % (len(objects) + 1, xref)
    )
    return out.getvalue()


def pdf(page_streams: Sequence[bytes]) -> bytes:
    return _pdf_file(page_streams, _references(FIRST_STREAM_NUMBER, len(page_streams)))


def word_part(root: str, body: str) -> bytes:
    return (
        f'<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
        f"<w:{root} {WORD_NAMESPACES}>{body}</w:{root}>"
    ).encode()


def document(body: str) -> bytes:
    return word_part("document", f"<w:body>{body}</w:body>")


def docx(main_part: bytes | None, parts: Sequence[tuple[str, bytes]] = ()) -> bytes:
    out = io.BytesIO()
    with zipfile.ZipFile(out, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        if main_part is not None:
            archive.writestr(DOCUMENT_MEMBER, main_part)
        for name, content in parts:
            archive.writestr(name, content)
    return out.getvalue()
