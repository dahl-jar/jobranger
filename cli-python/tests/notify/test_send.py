from __future__ import annotations

import contextlib
import ipaddress
import socket
import ssl
import threading
from dataclasses import dataclass
from datetime import UTC, datetime, timedelta
from typing import TYPE_CHECKING

import httpx
import pytest
from cryptography import x509
from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.x509.oid import NameOID
from mail_fakes import (
    ADDRESS,
    RESEND_EMAIL,
    RESEND_KEY,
    SMTP_EMAIL,
    SMTP_PASSWORD,
    SMTP_URL,
    SMTP_USER,
    FakeSMTP,
    ResendRecorder,
)

from jobranger.notify.email import RenderedDigest
from jobranger.notify.send import (
    RESEND_URL,
    Addresses,
    EmailError,
    build_message,
    send_email,
    send_resend,
    send_smtp,
)
from jobranger.settings import EmailConfig

if TYPE_CHECKING:
    from pathlib import Path

DEADLINE_SLACK_SECONDS = 2
LOOPBACK = "127.0.0.1"
SENDER = "jobranger <sender@example.test>"
SMTPS_URL = "smtps://smtp.example.test"
RUN_KEY = "run-1"
ADDRESSES = Addresses(SENDER, ADDRESS)
RENDERED = RenderedDigest(
    subject="jobranger: 1 match, Thursday 8 October",
    html="<p>One strong fit</p>",
    text="One strong fit\n",
)


def test_should_require_starttls_for_smtp_scheme(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    server = FakeSMTP().install(monkeypatch)

    send_smtp(
        SMTP_URL, SMTP_USER, SMTP_PASSWORD, build_message(RENDERED, SENDER, ADDRESS)
    )

    assert server.calls == [
        "connect",
        "ehlo",
        "starttls",
        "ehlo",
        "login",
        "send_message",
        "quit",
    ]


def test_should_refuse_smtp_when_server_lacks_starttls(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    server = FakeSMTP(offers_starttls=False).install(monkeypatch)

    with pytest.raises(EmailError) as raised:
        send_smtp(
            SMTP_URL, SMTP_USER, SMTP_PASSWORD, build_message(RENDERED, SENDER, ADDRESS)
        )

    assert (raised.value.reason, "login" in server.calls) == (
        "The SMTP server at smtp.example.test:587 does not offer STARTTLS.",
        False,
    )


def test_should_skip_login_without_smtp_user(monkeypatch: pytest.MonkeyPatch) -> None:
    server = FakeSMTP().install(monkeypatch)

    send_smtp(SMTP_URL, None, None, build_message(RENDERED, SENDER, ADDRESS))

    assert server.logins == []


def test_should_send_digest_to_resend_with_key() -> None:
    recorder = ResendRecorder()

    send_resend(
        RESEND_KEY,
        RENDERED,
        ADDRESSES,
        recorder.client(),
        RUN_KEY,
    )

    request = recorder.requests[0]
    assert (
        str(request.url),
        request.headers["Authorization"],
        request.headers["Idempotency-Key"],
        recorder.sent(),
    ) == (
        RESEND_URL,
        f"Bearer {RESEND_KEY}",
        RUN_KEY,
        {
            "from": SENDER,
            "to": [ADDRESS],
            "subject": RENDERED.subject,
            "html": RENDERED.html,
            "text": RENDERED.text,
        },
    )


@pytest.mark.parametrize(
    "key", ["re_fak\u00eb", "re_fake\x7fkey"], ids=["non-ascii", "control character"]
)
def test_should_refuse_resend_key_before_sending(key: str) -> None:
    recorder = ResendRecorder()

    with pytest.raises(EmailError) as raised:
        send_resend(key, RENDERED, ADDRESSES, recorder.client(), RUN_KEY)

    assert (raised.value.reason, recorder.requests) == (
        "The stored Resend API key has characters an API key cannot have."
        " Add one with: jobranger init",
        [],
    )


@pytest.mark.parametrize(
    ("email", "secret", "reason"),
    [
        (
            RESEND_EMAIL,
            None,
            "No Resend API key is stored. Add one with: jobranger init",
        ),
        (
            SMTP_EMAIL,
            None,
            "No SMTP password is stored. Add one with: jobranger init",
        ),
        (
            EmailConfig(via="resend"),
            RESEND_KEY,
            "No email address is set. Add one with: jobranger init",
        ),
        (
            EmailConfig(address=ADDRESS, via="smtp"),
            SMTP_PASSWORD,
            "No SMTP server is set. Add one with: jobranger init",
        ),
    ],
    ids=["resend key", "smtp password", "address", "smtp server"],
)
def test_should_refuse_send_when_setting_is_missing(
    monkeypatch: pytest.MonkeyPatch, email: EmailConfig, secret: str | None, reason: str
) -> None:
    server = FakeSMTP().install(monkeypatch)
    recorder = ResendRecorder()

    with pytest.raises(EmailError) as raised:
        send_email(email, secret, RENDERED, recorder.client(), RUN_KEY)

    assert (raised.value.reason, server.calls, recorder.requests) == (reason, [], [])


@pytest.mark.parametrize("url", [SMTP_URL, SMTPS_URL], ids=["starttls", "smtps"])
def test_should_verify_server_certificate(
    monkeypatch: pytest.MonkeyPatch, url: str
) -> None:
    server = FakeSMTP().install(monkeypatch)

    send_smtp(url, SMTP_USER, SMTP_PASSWORD, build_message(RENDERED, SENDER, ADDRESS))

    assert [
        (context.verify_mode, context.check_hostname) for context in server.contexts
    ] == [(ssl.CERT_REQUIRED, True)]


def test_should_refuse_non_ascii_login_before_connecting(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    server = FakeSMTP().install(monkeypatch)

    with pytest.raises(EmailError) as raised:
        send_smtp(
            SMTP_URL,
            SMTP_USER,
            "pass\u00f8rd",
            build_message(RENDERED, SENDER, ADDRESS),
        )

    assert (raised.value.reason, server.calls) == (
        "The SMTP username and password must be plain ASCII.",
        [],
    )


def test_should_refuse_resend_redirect_without_following_it() -> None:
    requests: list[httpx.Request] = []

    def redirect(request: httpx.Request) -> httpx.Response:
        requests.append(request)
        if request.url.host == "api.resend.com":
            return httpx.Response(
                307, headers={"Location": "http://sink.example.test/"}
            )
        return httpx.Response(200, json={"id": "email-1"})

    client = httpx.Client(
        transport=httpx.MockTransport(redirect), follow_redirects=True
    )

    with pytest.raises(EmailError) as raised:
        send_resend(RESEND_KEY, RENDERED, ADDRESSES, client, RUN_KEY)

    assert (raised.value.reason, len(requests)) == (
        "Resend answered with a redirect (307), so the email was not sent.",
        1,
    )


class _HelloCatcher:
    def __init__(self, implicit_tls: bool) -> None:
        self.implicit_tls = implicit_tls
        self.listener = socket.create_server(("127.0.0.1", 0))
        self.port = self.listener.getsockname()[1]
        self.hello = b""
        self.ehlo = b""
        self.thread = threading.Thread(target=self._serve, daemon=True)
        self.thread.start()

    def _serve(self) -> None:
        self.listener.settimeout(DEADLINE_SLACK_SECONDS)
        try:
            connection, _ = self.listener.accept()
        except OSError:
            return
        with connection:
            connection.settimeout(DEADLINE_SLACK_SECONDS)
            reader = connection.makefile("rb")
            if not self.implicit_tls:
                connection.sendall(b"220 ready\r\n")
                self.ehlo = reader.readline()
                connection.sendall(b"250-sink\r\n250 STARTTLS\r\n")
                reader.readline()
                connection.sendall(b"220 go ahead\r\n")
            with contextlib.suppress(OSError):
                self.hello = connection.recv(4096)


@pytest.mark.parametrize(
    ("scheme", "implicit_tls"),
    [("smtp", False), ("smtps", True)],
    ids=["starttls", "smtps"],
)
def test_should_name_server_in_tls_handshake(scheme: str, implicit_tls: bool) -> None:
    catcher = _HelloCatcher(implicit_tls)

    with pytest.raises(EmailError):
        send_smtp(
            f"{scheme}://localhost:{catcher.port}",
            None,
            None,
            build_message(RENDERED, SENDER, ADDRESS),
        )

    catcher.thread.join()
    catcher.listener.close()
    assert b"localhost" in catcher.hello


@dataclass(frozen=True)
class _Identity:
    cert: Path
    key: Path


@pytest.fixture(scope="module")
def loopback_identity(tmp_path_factory: pytest.TempPathFactory) -> _Identity:
    folder = tmp_path_factory.mktemp("tls")
    key = ec.generate_private_key(ec.SECP256R1())
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, LOOPBACK)])
    now = datetime.now(tz=UTC)
    cert = (
        x509.CertificateBuilder()
        .subject_name(name)
        .issuer_name(name)
        .public_key(key.public_key())
        .serial_number(x509.random_serial_number())
        .not_valid_before(now - timedelta(days=1))
        .not_valid_after(now + timedelta(days=1))
        .add_extension(
            x509.SubjectAlternativeName(
                [x509.IPAddress(ipaddress.ip_address(LOOPBACK))]
            ),
            critical=False,
        )
        .add_extension(x509.BasicConstraints(ca=True, path_length=None), critical=True)
        .add_extension(
            x509.KeyUsage(
                digital_signature=True,
                content_commitment=False,
                key_encipherment=False,
                data_encipherment=False,
                key_agreement=False,
                key_cert_sign=True,
                crl_sign=False,
                encipher_only=False,
                decipher_only=False,
            ),
            critical=True,
        )
        .add_extension(
            x509.SubjectKeyIdentifier.from_public_key(key.public_key()), critical=False
        )
        .sign(key, hashes.SHA256())
    )
    identity = _Identity(folder / "cert.pem", folder / "key.pem")
    identity.cert.write_bytes(cert.public_bytes(serialization.Encoding.PEM))
    identity.key.write_bytes(
        key.private_bytes(
            serialization.Encoding.PEM,
            serialization.PrivateFormat.PKCS8,
            serialization.NoEncryption(),
        )
    )
    return identity


class _TlsServer:
    def __init__(self, identity: _Identity) -> None:
        self.context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        self.context.load_cert_chain(identity.cert, identity.key)
        self.ehlo = b""
        self.listener = socket.create_server((LOOPBACK, 0))
        self.port = self.listener.getsockname()[1]
        self.thread = threading.Thread(target=self._serve, daemon=True)
        self.thread.start()

    def _serve(self) -> None:
        self.listener.settimeout(DEADLINE_SLACK_SECONDS)
        try:
            connection, _ = self.listener.accept()
        except OSError:
            return
        connection.settimeout(DEADLINE_SLACK_SECONDS)
        with (
            contextlib.suppress(OSError),
            self.context.wrap_socket(connection, server_side=True) as secure,
        ):
            secure.sendall(b"220 ready\r\n")
            self.ehlo = secure.makefile("rb").readline()

    def url(self) -> str:
        return f"smtps://{LOOPBACK}:{self.port}"


def test_should_refuse_server_with_untrusted_certificate(
    loopback_identity: _Identity,
) -> None:
    server = _TlsServer(loopback_identity)

    with pytest.raises(EmailError) as raised:
        send_smtp(server.url(), None, None, build_message(RENDERED, SENDER, ADDRESS))

    server.thread.join()
    server.listener.close()
    assert raised.value.kind == "tls_certificate"
