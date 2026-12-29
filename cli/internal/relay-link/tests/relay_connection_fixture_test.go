package relaylinktests

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

const (
	siteOrigin       = "https://site.example.test"
	peerLimit        = 5 * time.Second
	openingToken     = "a+b&c"
	openingHandshake = `{"protocol":"json","version":1}` + "\x1e"
	hubPing          = `{"type":6}` + "\x1e"
	normalClose      = "\x03\xe8"
)

func installOpeningTransport(t *testing.T, transport http.RoundTripper) {
	t.Helper()
	original := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = original })
}

func servePeer(t *testing.T, answer func(string) string, script func(net.Conn) error) string {
	t.Helper()
	var peers sync.Map
	var scripts sync.WaitGroup
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		scripts.Add(1)
		defer scripts.Done()
		err := answerOpening(writer, request, &peers, answer, script)
		if err != nil {
			t.Error(err)
		}
	}))
	installOpeningTransport(t, server.Client().Transport)
	t.Cleanup(func() {
		server.Close()
		peers.Range(func(peer, _ any) bool { peer.(net.Conn).Close(); return true })
		scripts.Wait()
	})
	return server.URL + "/"
}

func answerOpening(writer http.ResponseWriter, request *http.Request, peers *sync.Map, answer func(string) string, script func(net.Conn) error) error {
	if err := validateOpening(request); err != nil {
		return err
	}
	if request.URL.RawQuery != "access_token=a%2Bb%26c" {
		return errors.New("incorrect token escaping")
	}
	peer, _, err := http.NewResponseController(writer).Hijack()
	if err != nil {
		return err
	}
	peers.Store(peer, true)
	defer peers.Delete(peer)
	defer peer.Close()
	if err := peer.SetDeadline(time.Now().Add(peerLimit)); err != nil {
		return err
	}
	if _, err := io.WriteString(peer, answer(request.Header.Get("Sec-WebSocket-Key"))); err != nil {
		return err
	}
	return script(peer)
}

func validateOpening(request *http.Request) error {
	if len(request.Header.Values("Origin")) != 0 {
		return errors.New("unexpected Origin header")
	}
	token := request.URL.Query().Get("access_token")
	if request.Method != http.MethodGet || request.URL.Path != "/hub" || request.URL.RawQuery != "access_token="+url.QueryEscape(token) {
		return errors.New("expected GET /hub with one escaped access token")
	}
	for name, value := range map[string]string{"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13"} {
		if values := request.Header.Values(name); len(values) != 1 || values[0] != value {
			return fmt.Errorf("unexpected %s header", name)
		}
	}
	return validateNonce(request.Header.Values("Sec-WebSocket-Key"))
}

func validateNonce(keys []string) error {
	if len(keys) != 1 {
		return errors.New("expected one websocket key")
	}
	nonce, err := base64.StdEncoding.Strict().DecodeString(keys[0])
	if err != nil || len(nonce) != 16 {
		return errors.New("expected 16-byte websocket nonce")
	}
	return nil
}

func switchingProtocols(key string) string {
	digest := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(digest[:]) + "\r\n\r\n"
}

func readMessage(reader io.Reader) (byte, []byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return 0, nil, err
	}
	if header[1]&0x80 == 0 {
		return 0, nil, errors.New("missing client mask")
	}
	length, err := openingLength(reader, header[1]&0x7f)
	if err != nil {
		return 0, nil, err
	}
	var mask [4]byte
	if _, err := io.ReadFull(reader, mask[:]); err != nil {
		return 0, nil, err
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		return 0, nil, err
	}
	for i := range payload {
		payload[i] ^= mask[i%len(mask)]
	}
	return header[0], payload, nil
}

func openingLength(reader io.Reader, code byte) (uint64, error) {
	switch code {
	case 126:
		var length uint16
		err := binary.Read(reader, binary.BigEndian, &length)
		return uint64(length), err
	case 127:
		var length uint64
		if err := binary.Read(reader, binary.BigEndian, &length); err != nil {
			return 0, err
		}
		if length > 65536 {
			return 0, errors.New("client frame too large")
		}
		return length, nil
	default:
		return uint64(code), nil
	}
}

func serverMessage(first byte, payload []byte) []byte {
	header := []byte{first}
	switch {
	case len(payload) < 126:
		header = append(header, byte(len(payload)))
	case len(payload) <= math.MaxUint16:
		header = binary.BigEndian.AppendUint16(append(header, 126), uint16(len(payload)))
	default:
		header = binary.BigEndian.AppendUint64(append(header, 127), uint64(len(payload)))
	}
	return append(header, payload...)
}

type browserTransport struct {
	next   http.RoundTripper
	handle string
}

func (transport browserTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Path == "/hub" && request.URL.RawQuery == "access_token="+url.QueryEscape(transport.handle) {
		request = request.Clone(request.Context())
		request.Header.Set("Origin", siteOrigin)
	}
	return transport.next.RoundTrip(request)
}

func pipePeer(t *testing.T, script func(net.Conn) error) string {
	t.Helper()
	client, peer := net.Pipe()
	transport := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return client, nil }}
	installOpeningTransport(t, transport)
	done := make(chan error, 1)
	go func() {
		err := script(peer)
		peer.Close()
		done <- err
	}()
	t.Cleanup(func() {
		transport.CloseIdleConnections()
		client.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return "http://127.0.0.1"
}

func openingRequest(peer net.Conn) (string, error) {
	request, err := http.ReadRequest(bufio.NewReader(peer))
	if err != nil {
		return "", err
	}
	defer request.Body.Close()
	return request.Header.Get("Sec-WebSocket-Key"), validateOpening(request)
}

func expectOpeningFrame(peer net.Conn, first byte, text string) error {
	kind, payload, err := readMessage(peer)
	if err != nil {
		return err
	}
	if kind != first || string(payload) != text {
		return fmt.Errorf("frame %x %q, want %x %q", kind, payload, first, text)
	}
	return nil
}

func answerHandshake(peer net.Conn, reply string) error {
	if err := expectOpeningFrame(peer, 0x81, openingHandshake); err != nil {
		return err
	}
	_, err := peer.Write(serverMessage(0x81, []byte(reply+"\x1e")))
	return err
}

func answerCallerClose(peer net.Conn) error {
	if err := expectOpeningFrame(peer, 0x88, normalClose); err != nil {
		return err
	}
	_, err := peer.Write(serverMessage(0x88, []byte(normalClose)))
	return err
}

func openingEOF(peer net.Conn) error {
	var input [1]byte
	count, err := peer.Read(input[:])
	if count != 0 || !errors.Is(err, io.EOF) {
		return fmt.Errorf("expected peer EOF, read %d bytes: %w", count, err)
	}
	return nil
}

func requireSuccess(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
