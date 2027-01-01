package webrequeststests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	firstURL  = "https://a.test/x"
	secondURL = "https://b.test/y"
)

type fakeSite func(*http.Request) (*http.Response, error)

func (site fakeSite) RoundTrip(request *http.Request) (*http.Response, error) { return site(request) }

type visits struct {
	mutex    sync.Mutex
	starts   []float64
	requests []*http.Request
}

func (history *visits) client(script func(int, *http.Request) (*http.Response, error)) *webrequests.Client {
	return webrequests.NewClient(fakeSite(func(request *http.Request) (*http.Response, error) {
		history.mutex.Lock()
		index := len(history.starts)
		history.starts = append(history.starts, time.Since(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)).Seconds())
		history.requests = append(history.requests, request)
		history.mutex.Unlock()
		return script(index, request)
	}))
}

func (history *visits) check(t *testing.T, expected ...float64) {
	t.Helper()
	if !slices.Equal(history.starts, expected) {
		t.Fatalf("starts %v, want %v", history.starts, expected)
	}
}

func answer(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func redirect(status int, target string) *http.Response {
	response := answer(status, "ok")
	response.Header.Set("Location", target)
	return response
}

func delayed(status int, values ...string) *http.Response {
	response := answer(status, "busy")
	response.Header["Retry-After"] = values
	return response
}
func success(int, *http.Request) (*http.Response, error) { return answer(200, "ok"), nil }

type pageBody struct {
	read   func([]byte) (int, error)
	closed bool
}

func (body *pageBody) Read(buffer []byte) (int, error) { return body.read(buffer) }
func (body *pageBody) Close() error                    { body.closed = true; return nil }
func start(ctx context.Context, client *webrequests.Client, address string) <-chan error {
	result := make(chan error, 1)
	go func() { _, err := client.Get(ctx, webrequests.Request{URL: address, MaxAttempts: 1}); result <- err }()
	return result
}

func requireAll(t *testing.T, results ...error) {
	t.Helper()
	for _, err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func requireEmpty(t *testing.T, response webrequests.Response) {
	t.Helper()
	if response.Status != 0 || response.URL != nil || response.Body != nil {
		t.Fatalf("unexpected response %+v", response)
	}
}

func timedCase(t *testing.T, name string, check func(*testing.T, *visits)) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			check(t, new(visits))
		})
	})
}

func (history *visits) recoverAfter(first func() (*http.Response, error)) *webrequests.Client {
	return history.client(func(index int, request *http.Request) (*http.Response, error) {
		if index == 0 {
			return first()
		}
		return success(index, request)
	})
}

func requireOverflow(t *testing.T, history *visits, response webrequests.Response, err error) {
	t.Helper()
	if !errors.Is(err, webrequests.ErrBodyTooLarge) || len(history.starts) != 1 {
		t.Fatalf("overflow after %d sends: %v", len(history.starts), err)
	}
	requireEmpty(t, response)
}

func (history *visits) afterDelay(status int, values ...string) *webrequests.Client {
	return history.recoverAfter(func() (*http.Response, error) { return delayed(status, values...), nil })
}

func (history *visits) afterSendError(cause error) *webrequests.Client {
	return history.recoverAfter(func() (*http.Response, error) { return nil, cause })
}
