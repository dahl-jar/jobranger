package airequests

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"time"
)

type Limits struct {
	Retries        int
	RefuseWaitOver time.Duration
	TimeoutText    string
}

type Request struct {
	Method, URL string
	Header      http.Header
	Body        []byte
}

type Client struct {
	transport http.RoundTripper
	limits    Limits
	random    func() float64
}

const (
	attemptTimeout    = 120 * time.Second
	replyLimit        = 32 << 20
	defaultRetries    = 4
	refusalLimit      = 120 * time.Second
	connectionMessage = "Connection error."
	idleTimeout       = 90 * time.Second
	idleConnections   = 100
	readBlock         = 32 << 10
)

var errInvalidRequest = errors.New("invalid request")

func AnthropicLimits() Limits {
	return Limits{Retries: defaultRetries, TimeoutText: "Request timed out or interrupted. This could be due to a network timeout, dropped connection, or request cancellation. See https://docs.anthropic.com/en/api/errors#long-requests for more details."}
}

func OpenAILimits() Limits {
	return Limits{Retries: defaultRetries, RefuseWaitOver: refusalLimit, TimeoutText: "Request timed out."}
}

func Transport(useProxy bool) http.RoundTripper {
	protocols := new(http.Protocols)
	const allowHTTP1 = true
	protocols.SetHTTP1(allowHTTP1)
	transport := &http.Transport{Protocols: protocols, DisableCompression: true, IdleConnTimeout: idleTimeout, MaxIdleConns: idleConnections}
	if useProxy {
		transport.Proxy = http.ProxyFromEnvironment
	}
	return transport
}

func NewClient(transport http.RoundTripper, limits Limits, random func() float64) *Client {
	limits.Retries = max(0, limits.Retries)
	if random == nil {
		random = rand.Float64
	}
	return &Client{transport: transport, limits: limits, random: random}
}

func (client *Client) Send(ctx context.Context, request Request) (Reply, error) {
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return Reply{}, err
		}
		reply, err := client.attempt(ctx, request)
		if cause := ctx.Err(); cause != nil {
			return Reply{}, cause
		}
		if errors.Is(err, errInvalidRequest) {
			return Reply{}, &Error{Kind: Connection, Message: connectionMessage}
		}
		if attempt >= client.limits.Retries {
			return reply, err
		}
		delay, retry := client.nextWait(reply, err, attempt)
		if !retry {
			return reply, err
		}
		if err := wait(ctx, delay); err != nil {
			return Reply{}, err
		}
	}
}

func (client *Client) nextWait(reply Reply, err error, attempt int) (time.Duration, bool) {
	if err != nil {
		if failure, ok := errors.AsType[*Error](err); ok && failure.Kind == Connection {
			return client.backoff(attempt), true
		}
		return 0, false
	}
	if reply.Status >= http.StatusOK && reply.Status < http.StatusMultipleChoices {
		return 0, false
	}
	return client.retryWait(reply, attempt)
}

func (client *Client) attempt(ctx context.Context, request Request) (Reply, error) {
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	var body io.Reader
	if request.Method == http.MethodPost {
		body = bytes.NewReader(request.Body)
	}
	outgoing, err := http.NewRequestWithContext(ctx, request.Method, request.URL, body)
	if err != nil {
		return Reply{}, errInvalidRequest
	}
	if request.Header != nil {
		outgoing.Header = request.Header.Clone()
	}
	outgoing.Header.Set("User-Agent", "")
	response, err := client.transport.RoundTrip(outgoing)
	var reply Reply
	if err == nil {
		reply, err = readReply(response)
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Reply{}, &Error{Kind: Connection, Message: client.limits.TimeoutText}
	}
	if errors.Is(err, errReplyTooLarge) {
		return Reply{}, &Error{Kind: Server, Message: errReplyTooLarge.Error()}
	}
	if err != nil {
		return Reply{}, &Error{Kind: Connection, Message: connectionMessage}
	}
	return reply, nil
}

var errReplyTooLarge = fmt.Errorf("response body passed the cap of %d bytes", replyLimit)

func readReply(response *http.Response) (Reply, error) {
	defer closeAfterRead(response.Body)
	reader := io.LimitReader(response.Body, replyLimit+1)
	body := make([]byte, 0, readBlock)
	for len(body) < replyLimit {
		if len(body) == cap(body) {
			grown := make([]byte, len(body), min(2*cap(body), replyLimit))
			copy(grown, body)
			body = grown
		}
		count, err := reader.Read(body[len(body):cap(body)])
		body = body[:len(body)+count]
		if errors.Is(err, io.EOF) {
			return Reply{Status: response.StatusCode, Header: response.Header, Body: body}, nil
		}
		if err != nil {
			return Reply{}, err
		}
	}
	var probe [1]byte
	if count, err := io.ReadFull(reader, probe[:]); count > 0 {
		return Reply{}, errReplyTooLarge
	} else if !errors.Is(err, io.EOF) {
		return Reply{}, err
	}
	return Reply{Status: response.StatusCode, Header: response.Header, Body: body}, nil
}

func closeAfterRead(body io.Closer) {
	if err := body.Close(); err != nil {
		return
	}
}
