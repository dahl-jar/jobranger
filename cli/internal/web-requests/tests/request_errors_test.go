package webrequeststests

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

func TestShouldRetrySelectedStatuses(t *testing.T) {
	t.Parallel()
	for status, starts := range map[int][]float64{
		429: {0, 30, 60},
		500: {0, 10, 20},
		502: {0, 10, 20},
		503: {0, 10, 20},
		504: {0, 10, 20},
		408: {0, 0},
		501: {0, 10},
		999: {0, 10},
	} {
		name := "should stop after status "
		if len(starts) == 3 {
			name = "should retry status "
		}
		timedCase(t, name+strconv.Itoa(status), func(t *testing.T, history *visits) {
			t.Helper()
			client := history.client(func(int, *http.Request) (*http.Response, error) { return answer(status, "status"), nil })

			response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

			requireAll(t, err)
			if response.Status != status || string(response.Body) != "status" {
				t.Fatalf("response %+v", response)
			}
			if len(starts) == 2 {
				requireAll(t, <-start(t.Context(), client, firstURL))
			}
			history.check(t, starts...)
		})
	}
}

func TestShouldReportOriginalHost(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"should return the body for 200", 200, "ok"},
		{"should return the body for 299", 299, "ok"},
		{"should report the original host for 300", 300, ""},
		{"should report the original host for 410", 410, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var history visits
			client := history.client(func(index int, _ *http.Request) (*http.Response, error) {
				if index == 0 {
					return redirect(302, secondURL), nil
				}
				return answer(tc.status, "ok"), nil
			})

			body, err := client.Page(t.Context(), webrequests.Request{URL: firstURL})

			if tc.body != "" {
				requireAll(t, err)
				if string(body) != tc.body {
					t.Fatalf("body %q", body)
				}
				return
			}
			failure, ok := errors.AsType[*webrequests.StatusError](err)
			if !ok || failure.Host != "a.test" || failure.Status != tc.status || err.Error() != "source answered status="+strconv.Itoa(tc.status)+" host=a.test" || body != nil {
				t.Fatalf("body %q, status %v", body, err)
			}
		})
	}
}

func requireRefusal(t *testing.T, err error, reason string) {
	t.Helper()
	failure, ok := errors.AsType[*webrequests.RefusedError](err)
	if !ok || failure.Reason != reason || err.Error() != "request refused reason="+reason {
		t.Fatalf("want refusal %q, got %v", reason, err)
	}
}

func TestShouldRefuseInvalidURLs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, address, target, reason string
		sends                         int
	}{
		{"should refuse a relative URL", "/x", "", "relative url", 0},
		{"should refuse a file URL", "file:///x", "", "unsupported scheme scheme=file", 0},
		{"should refuse a missing host", "https:///x", "", "invalid url", 0},
		{"should refuse a file redirect", firstURL, "file:///x", "unsupported scheme scheme=file", 1},
		{"should refuse a malformed redirect", firstURL, "http://%zz", "unreadable redirect", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var history visits
			client := history.client(func(int, *http.Request) (*http.Response, error) { return redirect(302, tc.target), nil })

			_, err := client.Get(t.Context(), webrequests.Request{URL: tc.address})

			requireRefusal(t, err, tc.reason)
			if len(history.starts) != tc.sends {
				t.Fatalf("sends %d", len(history.starts))
			}
		})
	}
}

func TestShouldRetryFailedSends(t *testing.T) {
	t.Parallel()
	for _, cause := range []error{io.EOF, tls.RecordHeaderError{Msg: "bad header"}} {
		timedCase(t, "should retry after "+cause.Error(), func(t *testing.T, history *visits) {
			t.Helper()
			client := history.afterSendError(cause)

			response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

			requireAll(t, err)
			history.check(t, 0, 10)
			if string(response.Body) != "ok" {
				t.Fatalf("body %q", response.Body)
			}
		})
	}
}

func interrupted(cause error) *http.Response {
	response := answer(200, "")
	response.Body = &pageBody{read: func(buffer []byte) (int, error) { return copy(buffer, "x"), cause }}
	return response
}

func TestShouldKeepReadCause(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		client := history.client(redirectThenInterrupt)

		response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL, MaxAttempts: 1})

		requireEmpty(t, response)
		if !errors.Is(err, io.ErrUnexpectedEOF) || err.Error() != "web request failed host=a.test: unexpected EOF" {
			t.Fatalf("read error %v", err)
		}
		requireAll(t, <-start(t.Context(), client, secondURL))
		history.check(t, 0, 0, 10)
	})
}

func (history *visits) stalledClient(stage string) *webrequests.Client {
	return history.client(func(_ int, request *http.Request) (*http.Response, error) {
		ctx := request.Context()
		switch stage {
		case "send":
			<-ctx.Done()
			return nil, ctx.Err()
		case "body":
			response := answer(200, "")
			response.Body = &pageBody{read: func([]byte) (int, error) { <-ctx.Done(); return 0, ctx.Err() }}
			return response, nil
		default:
			return delayed(429, "300"), nil
		}
	})
}

func TestShouldSeparateHopTimeout(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{"send", "body"} {
		timedCase(t, "should time out during "+stage, func(t *testing.T, history *visits) {
			t.Helper()
			client := history.stalledClient(stage)
			before := time.Now()

			_, err := client.Get(t.Context(), webrequests.Request{URL: firstURL, MaxAttempts: 2})

			history.check(t, 0, 130)
			if time.Since(before) != 250*time.Second || !errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || err.Error() != "web request failed host=a.test: i/o timeout" {
				t.Fatalf("timeout after %s: %v", time.Since(before), err)
			}
		})
	}
}

func TestShouldSkipCancelledRequest(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		client := history.client(success)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		request := webrequests.Request{URL: "https://www.finn.no"}

		_, err := client.Get(ctx, request)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel: %v", err)
		}
		requireAll(t, <-start(t.Context(), client, request.URL))
		history.check(t, 0)
	})
}

func TestShouldStopOnParentDeadline(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{"send", "body", "wait"} {
		timedCase(t, "should honor the parent deadline during "+stage, func(t *testing.T, history *visits) {
			t.Helper()
			client := history.stalledClient(stage)
			before := time.Now()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			_, err := client.Get(ctx, webrequests.Request{URL: firstURL})

			history.check(t, 0)
			if time.Since(before) != time.Second || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("deadline after %s: %v", time.Since(before), err)
			}
		})
	}
}

func redirectThenInterrupt(index int, request *http.Request) (*http.Response, error) {
	switch index {
	case 0:
		return redirect(302, secondURL), nil
	case 1:
		return interrupted(io.ErrUnexpectedEOF), nil
	default:
		return success(index, request)
	}
}
