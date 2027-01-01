package webrequests

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	invalidURL      = "invalid url"
	SchemeHTTP      = "http"
	SchemeHTTPS     = "https"
	defaultAttempts = 3
	defaultBody     = 10 << 20
	maxRedirects    = 5
	hopTimeout      = 120 * time.Second
	userAgent       = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/127.0.0.0 Safari/537.36"
)

type Client struct {
	transport http.RoundTripper
	limits    hostLimits
}

func NewClient(transport http.RoundTripper) *Client {
	return &Client{
		transport: transport,
		limits:    hostLimits{arrivals: make(map[string]time.Time)},
	}
}

type Request struct {
	URL         string
	Header      http.Header
	MaxAttempts int
	MaxBody     int64
	MaxWait     time.Duration
}

type Response struct {
	Status int
	URL    *url.URL
	Body   []byte
}

func (client *Client) Get(ctx context.Context, request Request) (Response, error) {
	response, _, err := client.fetch(ctx, request)
	return response, err
}

func (client *Client) fetch(ctx context.Context, request Request) (Response, string, error) {
	if err := ctx.Err(); err != nil {
		return Response{}, "", err
	}

	original, err := url.Parse(request.URL)
	if err != nil {
		return Response{}, "", &RefusedError{Reason: invalidURL}
	}

	if request.MaxAttempts == 0 {
		request.MaxAttempts = defaultAttempts
	}
	if request.MaxBody == 0 {
		request.MaxBody = defaultBody
	}

	for attempt := 1; ; attempt++ {
		response, retry, err := client.follow(ctx, original, request)
		if ctx.Err() != nil {
			return Response{}, "", ctx.Err()
		}
		if !retry || attempt >= request.MaxAttempts {
			return response, hostName(original), err
		}
	}
}

func (client *Client) Page(ctx context.Context, request Request) ([]byte, error) {
	response, originalHost, err := client.fetch(ctx, request)
	if err != nil {
		return nil, err
	}

	if response.Status >= http.StatusOK && response.Status < http.StatusMultipleChoices {
		return response.Body, nil
	}

	return nil, &StatusError{
		Status: response.Status,
		Host:   originalHost,
	}
}

func (client *Client) follow(ctx context.Context, original *url.URL, request Request) (Response, bool, error) {
	current := original
	for hop := 0; hop <= maxRedirects; hop++ {
		if err := validateURL(current); err != nil {
			return Response{}, false, err
		}

		response, next, err := client.send(ctx, original, current, request)
		if err != nil {
			retry, cause := client.failure(ctx, hostName(original), hostName(current), err)
			return Response{}, retry, cause
		}

		if next == nil {
			return response, retryStatus(response.Status), nil
		}
		current = next
	}

	reason := fmt.Sprintf("more than %d redirects host=%s", maxRedirects, hostName(original))
	return Response{}, false, &RefusedError{Reason: reason}
}

func validateURL(address *url.URL) error {
	if !address.IsAbs() {
		return &RefusedError{Reason: "relative url"}
	}

	if address.Scheme != SchemeHTTPS && address.Scheme != SchemeHTTP {
		return &RefusedError{Reason: "unsupported scheme scheme=" + address.Scheme}
	}

	if address.Hostname() == "" {
		return &RefusedError{Reason: invalidURL}
	}

	return nil
}

func (client *Client) send(ctx context.Context, original, current *url.URL, request Request) (Response, *url.URL, error) {
	host := hostName(current)
	if err := client.limits.wait(ctx, host, request.MaxWait); err != nil {
		return Response{}, nil, err
	}

	deadline, cancel := context.WithTimeout(ctx, hopTimeout)
	defer cancel()

	outgoing, err := message(deadline, original, current, request.Header)
	if err != nil {
		return Response{}, nil, err
	}

	incoming, err := client.transport.RoundTrip(outgoing)
	if err != nil {
		return Response{}, nil, hopFailure(deadline, err)
	}
	defer closeIgnoringError(incoming.Body)

	client.limits.answered(host, incoming)
	next, err := destination(current, incoming)
	if err != nil || next != nil {
		return Response{}, next, hopFailure(deadline, err)
	}

	body, err := readBody(incoming.Body, request.MaxBody)
	if cause := hopFailure(deadline, err); cause != nil {
		return Response{}, nil, cause
	}

	return Response{
		Status: incoming.StatusCode,
		URL:    current,
		Body:   body,
	}, nil, nil
}

func closeIgnoringError(body io.Closer) {
	if err := body.Close(); err != nil {
		return
	}
}

func message(ctx context.Context, original, current *url.URL, headers http.Header) (*http.Request, error) {
	outgoing, err := http.NewRequestWithContext(ctx, http.MethodGet, current.String(), nil)
	if err != nil {
		return nil, err
	}

	outgoing.URL.RawQuery = escapeQuery(outgoing.URL.RawQuery)

	if SameOrigin(original, current) {
		for name, values := range headers {
			for _, value := range values {
				outgoing.Header.Add(name, value)
			}
		}
	}

	outgoing.Header.Set("User-Agent", userAgent)
	return outgoing, nil
}

func escapeQuery(query string) string {
	var escaped strings.Builder
	for i := range len(query) {
		value := query[i]
		if value >= '!' && value <= '~' {
			escaped.WriteByte(value)
		} else {
			fmt.Fprintf(&escaped, "%%%02X", value)
		}
	}
	return escaped.String()
}

func destination(current *url.URL, response *http.Response) (*url.URL, error) {
	switch response.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	default:
		return nil, nil
	}

	location := response.Header.Get("Location")
	if location == "" {
		return nil, nil
	}

	next, err := current.Parse(location)
	if err != nil {
		return nil, &RefusedError{Reason: "unreadable redirect"}
	}

	return next, nil
}

func hostName(address *url.URL) string {
	return strings.ToLower(address.Hostname())
}

func SameOrigin(left, right *url.URL) bool {
	return left.Scheme == right.Scheme &&
		hostName(left) == hostName(right) &&
		port(left) == port(right)
}

func port(address *url.URL) string {
	if explicit := address.Port(); explicit != "" {
		return explicit
	}

	if address.Scheme == SchemeHTTP {
		return "80"
	}
	return "443"
}

func readBody(body io.Reader, limit int64) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(body, limit+1))
	if int64(len(content)) > limit {
		return nil, ErrBodyTooLarge
	}
	if err != nil {
		return nil, err
	}

	return content, nil
}

func retryStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusInternalServerError,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}
