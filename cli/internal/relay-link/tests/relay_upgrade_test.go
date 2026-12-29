package relaylinktests

import (
	"context"
	"errors"
	"net"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	relaylink "github.com/dahl-jar/jobranger/cli/internal/relay-link"
)

const (
	openingAddress  = "ws://127.0.0.1/"
	openingEnvelope = `{"z": 1,"a":2}`
)

type openingTransport func(*http.Request) (*http.Response, error)

func (transport openingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func requireOpeningFailure(t *testing.T, connection *relaylink.Connection, err error, reason string, wait time.Duration) {
	t.Helper()
	failure, ok := errors.AsType[*relaylink.UnavailableError](err)
	if connection != nil || !ok || failure.Reason != reason || failure.RetryAfter != wait || reflect.TypeOf(err) != reflect.TypeOf(failure) {
		t.Fatalf("Open returned %T with unexpected cause or delay, want %s (%s)", err, reason, wait)
	}
}

func TestShouldExchangeExactBytesOverTLS(t *testing.T) {
	address := servePeer(t, switchingProtocols, exchangeOpeningEnvelope)
	ctx, cancel := context.WithTimeout(t.Context(), peerLimit)
	defer cancel()

	connection, err := relaylink.Open(ctx, "wss"+strings.TrimPrefix(address, "https"), openingToken)
	requireSuccess(t, err)
	defer connection.Close()

	requireSuccess(t, connection.Send(ctx, []byte(openingEnvelope)))

	if event := trafficEvent(t, connection, relaylink.Received); string(event.Envelope) != openingEnvelope {
		t.Fatalf("unexpected delivery: %+v", event)
	}
}

func exchangeOpeningEnvelope(peer net.Conn) error {
	if err := answerHandshake(peer, "{}"); err != nil {
		return err
	}
	if err := expectOpeningFrame(peer, 0x81, hubPing); err != nil {
		return err
	}
	invocation := `{"type":1,"invocationId":"1","target":"Send","arguments":[` + openingEnvelope + "]}\x1e"
	if err := expectOpeningFrame(peer, 0x81, invocation); err != nil {
		return err
	}
	completion := `{"type":3,"invocationId":"1"}` + "\x1e"
	delivery := receiveRecord(openingEnvelope)
	if _, err := peer.Write(serverMessage(0x81, []byte(completion+delivery))); err != nil {
		return err
	}
	return answerCallerClose(peer)
}

func TestShouldPreserveEarlyBytes(t *testing.T) {
	ping := make(chan struct{})
	address := servePeer(t, func(key string) string { return switchingProtocols(key) + "\x89\x03abc" }, func(peer net.Conn) error {
		expected := map[byte]string{0x81: openingHandshake, 0x8a: "abc"}
		for range 2 {
			first, text, err := readMessage(peer)
			if err != nil {
				return err
			}
			if want, ok := expected[first]; !ok || string(text) != want {
				return errors.New("expected handshake and early pong")
			}
			delete(expected, first)
		}
		if _, err := peer.Write(serverMessage(0x81, []byte("{}\x1e"))); err != nil {
			return err
		}
		return answerOpeningPing(peer, ping)
	})

	requireOpeningSuccess(t, address, ping)
}

func answerOpeningPing(peer net.Conn, ping chan<- struct{}) error {
	if err := expectOpeningFrame(peer, 0x81, hubPing); err != nil {
		return err
	}
	close(ping)
	return answerCallerClose(peer)
}

func requireOpeningSuccess(t *testing.T, address string, ping <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), peerLimit)
	defer cancel()
	connection, err := relaylink.Open(ctx, address, openingToken)
	requireSuccess(t, err)
	select {
	case <-ping:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	requireSuccess(t, connection.Close())
	requireOpeningEnd(t, connection, nil)
}

func TestShouldAcceptMixedCase(t *testing.T) {
	ping := make(chan struct{})
	address := servePeer(t, func(key string) string {
		reply := strings.Replace(switchingProtocols(key), "websocket", "WebSocket", 1)
		return strings.Replace(reply, "Connection: Upgrade", "Connection: close-me\r\nConnection: keep-alive, uPgRaDe", 1)
	}, func(peer net.Conn) error {
		if err := answerHandshake(peer, "{}"); err != nil {
			return err
		}
		return answerOpeningPing(peer, ping)
	})

	requireOpeningSuccess(t, address, ping)
}

func rejectOpening(t *testing.T, change func(http.Header)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		finished := make(chan struct{})
		address := pipePeer(t, func(peer net.Conn) error {
			defer close(finished)
			if err := writeSwitch(peer, 0); err != nil {
				return err
			}
			return openingEOF(peer)
		})
		next := http.DefaultTransport
		installOpeningTransport(t, openingTransport(func(request *http.Request) (*http.Response, error) {
			response, err := next.RoundTrip(request)
			if err != nil {
				return nil, err
			}
			change(response.Header)
			return response, nil
		}))

		connection, err := relaylink.Open(t.Context(), address, openingToken)

		requireOpeningFailure(t, connection, err, "relay upgrade failed", 0)
		synctest.Wait()
		select {
		case <-finished:
		default:
			t.Fatal("rejected socket still open")
		}
	})
}

func TestShouldRejectWrongAccept(t *testing.T) {
	rejectOpening(t, func(headers http.Header) {
		headers.Set("Sec-WebSocket-Accept", "wrong")
	})
}

func TestShouldRejectAmbiguousUpgrade(t *testing.T) {
	for _, tc := range []struct{ name, header, value string }{
		{"should reject duplicate accept", "Sec-WebSocket-Accept", "other"},
		{"should reject duplicate upgrade", "Upgrade", "websocket"},
		{"should reject extension", "Sec-WebSocket-Extensions", "deflate"},
		{"should reject protocol", "Sec-WebSocket-Protocol", "chat"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rejectOpening(t, func(headers http.Header) { headers.Add(tc.header, tc.value) })
		})
	}

	t.Run("should reject substring", func(t *testing.T) {
		rejectOpening(t, func(headers http.Header) { headers.Set("Connection", "xupgrade") })
	})
}

func TestShouldRejectUnsafeURL(t *testing.T) {
	for _, tc := range []struct{ name, address string }{
		{"should reject remote HTTP", "http://relay.example.test"},
		{"should reject remote WebSocket", "ws://192.0.2.1"},
		{"should reject credentials", "ws://user@127.0.0.1/"},
		{"should reject query", openingAddress + "?a=1"},
		{"should reject bare query", openingAddress + "?"},
		{"should reject fragment", openingAddress + "#abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installOpeningTransport(t, openingTransport(func(*http.Request) (*http.Response, error) {
				t.Error("unsafe URL reached the transport")
				return nil, errors.New("unexpected request")
			}))

			connection, err := relaylink.Open(t.Context(), tc.address, openingToken)

			requireOpeningFailure(t, connection, err, "relay upgrade failed", 0)
		})
	}
}

func TestShouldAllowLocalHTTP(t *testing.T) {
	for _, address := range []string{"http://LOCALHOST", "http://127.0.0.2", "http://[::1]"} {
		t.Run("should connect to "+address, func(t *testing.T) {
			ping := make(chan struct{})
			handshakePeer(t, "{}", func(peer net.Conn) error { return answerOpeningPing(peer, ping) })

			requireOpeningSuccess(t, address, ping)
		})
	}
}

func TestShouldLowercaseRelayHost(t *testing.T) {
	host := ""
	installOpeningTransport(t, openingTransport(func(request *http.Request) (*http.Response, error) {
		host = request.URL.Host
		return openingResponse(401), nil
	}))

	connection, err := relaylink.Open(t.Context(), "http://LOCALHOST:8080", openingToken)

	requireOpeningFailure(t, connection, err, "relay upgrade failed", 0)
	if host != "localhost:8080" {
		t.Errorf("host %q can go to a proxy, want localhost:8080", host)
	}
}

func openingResponse(status int) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: http.NoBody}
}

func TestShouldReturnUpgradeWait(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		value  string
		wait   time.Duration
	}{
		{"should return the wait when rate limited", 429, "30", 30 * time.Second},
		{"should ignore a retry date", 401, "Wed, 21 Oct 2037 07:28:00 GMT", 0},
		{"should ignore a retry delay that overflows", 401, "9223372037", 0},
		{"should return no wait without Retry-After", 401, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installOpeningTransport(t, openingTransport(func(request *http.Request) (*http.Response, error) {
				if err := validateOpening(request); err != nil {
					t.Error(err)
				}
				if request.URL.Scheme != "http" {
					t.Error("ws not mapped to http")
				}
				response := openingResponse(tc.status)
				if tc.value != "" {
					response.Header.Add("Retry-After", tc.value)
				}
				return response, nil
			}))

			connection, err := relaylink.Open(t.Context(), openingAddress, openingToken)

			requireOpeningFailure(t, connection, err, "relay upgrade failed", tc.wait)
		})
	}
}

func TestShouldAvoidRedirect(t *testing.T) {
	visits := 0
	installOpeningTransport(t, openingTransport(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host != "127.0.0.1" {
			visits++
			return openingResponse(401), nil
		}
		response := openingResponse(http.StatusFound)
		response.Header.Set("Location", "http://redirect.example.test/")
		return response, nil
	}))

	connection, err := relaylink.Open(t.Context(), openingAddress, openingToken)

	requireOpeningFailure(t, connection, err, "relay upgrade failed", 0)
	if visits != 0 {
		t.Errorf("redirect followed %d times", visits)
	}
}

func TestShouldHideToken(t *testing.T) {
	const privateText = "access_token=token"
	for _, tc := range []struct{ name, address string }{
		{"parse", "http://%zz/" + privateText},
		{"status", openingAddress},
		{"transport", openingAddress},
	} {
		t.Run("should hide the token on "+tc.name+" failure", func(t *testing.T) {
			installOpeningTransport(t, openingTransport(func(*http.Request) (*http.Response, error) {
				if tc.name == "transport" {
					return nil, errors.New(privateText)
				}
				response := openingResponse(401)
				response.Status = "401 " + privateText
				return response, nil
			}))

			connection, err := relaylink.Open(t.Context(), tc.address, "token")

			requireOpeningFailure(t, connection, err, "relay upgrade failed", 0)
		})
	}
}

func TestShouldCloseRefusedUpgrade(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		closed := make(chan error, 1)
		address := pipePeer(t, func(peer net.Conn) error {
			if _, err := openingRequest(peer); err != nil {
				return err
			}
			if _, err := peer.Write([]byte("HTTP/1.1 429 Too Many Requests\r\nContent-Length: 0\r\n\r\n")); err != nil {
				return err
			}
			closed <- openingEOF(peer)
			return nil
		})

		start := time.Now()
		connection, err := relaylink.Open(t.Context(), address, openingToken)

		requireOpeningFailure(t, connection, err, "relay upgrade failed", 0)
		requireSuccess(t, openingAt(t, closed, start, 0))
	})
}
