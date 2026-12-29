package relaylink

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type socket struct {
	body io.ReadWriteCloser
	raw  net.Conn
}

const (
	socketGUID     = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	nonceBytes     = 16
	upgradeFailure = "relay upgrade failed"
)

func upgrade(ctx context.Context, relayURL string, token string) (*socket, error) {
	stream := new(socket)
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { stream.raw = info.Conn }}
	request, err := upgradeRequest(httptrace.WithClientTrace(ctx, trace), relayURL, token)
	if err != nil {
		return nil, &UnavailableError{Reason: upgradeFailure}
	}
	response, err := upgradeTransport().RoundTrip(request)
	if err != nil {
		return nil, &UnavailableError{Reason: upgradeFailure}
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		wait := retryAfter(response.Header.Get("Retry-After"))
		discardResponse(response)
		return nil, &UnavailableError{Reason: upgradeFailure, RetryAfter: wait}
	}
	body, writable := response.Body.(io.ReadWriteCloser)
	if !writable {
		discardResponse(response)
		return nil, &UnavailableError{Reason: upgradeFailure}
	}
	stream.body = body
	if !accepts(response, request.Header.Get("Sec-WebSocket-Key")) {
		stream.discard()
		return nil, &UnavailableError{Reason: upgradeFailure}
	}
	return stream, nil
}

func upgradeTransport() http.RoundTripper {
	transport := http.DefaultTransport
	if defaults, ok := transport.(*http.Transport); ok {
		clone := defaults.Clone()
		clone.DisableKeepAlives = true
		return clone
	}
	return transport
}

func discardResponse(response *http.Response) {
	if err := response.Body.Close(); err != nil {
		return
	}
}

func invalidRelayURL(endpoint *url.URL, address string) bool {
	host := endpoint.Hostname()
	if endpoint.Scheme == "http" || endpoint.Scheme == "ws" {
		if host != "localhost" && !net.ParseIP(host).IsLoopback() {
			return true
		}
	}
	return host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery || strings.Contains(address, "#")
}

func upgradeRequest(ctx context.Context, address, token string) (*http.Request, error) {
	endpoint, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	endpoint.Host = strings.ToLower(endpoint.Host)
	if invalidRelayURL(endpoint, address) {
		return nil, errors.New("invalid relay URL")
	}
	switch endpoint.Scheme {
	case "ws":
		endpoint.Scheme = "http"
	case "wss":
		endpoint.Scheme = "https"
	case "http", "https":
	default:
		return nil, errors.New("invalid relay scheme")
	}
	endpoint.RawPath = strings.TrimRight(endpoint.EscapedPath(), "/") + "/hub"
	endpoint.Path, err = url.PathUnescape(endpoint.RawPath)
	if err != nil {
		return nil, err
	}
	endpoint.RawQuery = url.Values{"access_token": {token}}.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	var nonce [nonceBytes]byte
	rand.Read(nonce[:])
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Sec-WebSocket-Version", "13")
	request.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString(nonce[:]))
	return request, nil
}

func accepts(response *http.Response, key string) bool {
	headers := response.Header
	upgrades := headers.Values("Upgrade")
	if response.ProtoMajor != 1 || response.ProtoMinor != 1 || len(upgrades) != 1 || !asciiMatches(upgrades[0], "websocket") {
		return false
	}
	if len(headers.Values("Sec-WebSocket-Extensions")) != 0 || len(headers.Values("Sec-WebSocket-Protocol")) != 0 {
		return false
	}
	digest := sha1.Sum([]byte(key + socketGUID))
	values := headers.Values("Sec-WebSocket-Accept")
	if len(values) != 1 || values[0] != base64.StdEncoding.EncodeToString(digest[:]) {
		return false
	}
	return hasUpgradeToken(headers.Values("Connection"))
}

func hasUpgradeToken(lines []string) bool {
	for _, line := range lines {
		for token := range strings.SplitSeq(line, ",") {
			if asciiMatches(strings.Trim(token, " \t"), "upgrade") {
				return true
			}
		}
	}
	return false
}

func asciiMatches(value, lower string) bool {
	if len(value) != len(lower) {
		return false
	}
	for i := range len(value) {
		letter := value[i]
		if letter >= 'A' && letter <= 'Z' {
			letter += 'a' - 'A'
		}
		if letter != lower[i] {
			return false
		}
	}
	return true
}

func retryAfter(value string) time.Duration {
	seconds, err := strconv.ParseUint(value, 10, 64)
	if err != nil || seconds > math.MaxInt64/uint64(time.Second) {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

func (stream *socket) abort() error {
	raw := stream.raw
	for {
		secure, ok := raw.(*tls.Conn)
		if !ok {
			break
		}
		raw = secure.NetConn()
	}
	var transportErr error
	if raw != nil {
		transportErr = raw.Close()
	}
	bodyErr := stream.body.Close()
	if errors.Is(transportErr, net.ErrClosed) {
		transportErr = nil
	}
	if errors.Is(bodyErr, net.ErrClosed) {
		bodyErr = nil
	}
	return errors.Join(transportErr, bodyErr)
}

func (stream *socket) discard() {
	if err := stream.abort(); err != nil {
		return
	}
}
