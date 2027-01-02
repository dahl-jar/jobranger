package airequeststests

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
)

const direct = false

func TestShouldStopAtRedirect(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		hits.Add(1)
		if request.URL.Path != "/" || request.Method != http.MethodPost || request.Proto != "HTTP/1.1" || request.Header.Values("User-Agent") != nil || request.Header.Values("Accept-Encoding") != nil {
			t.Errorf("unexpected request: %s %s %s %v", request.Method, request.URL.Path, request.Proto, request.Header)
		}
		http.Redirect(writer, request, "/next", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	client := airequests.NewClient(airequests.Transport(direct), airequests.OpenAILimits(), nil)
	request := airequests.Request{Method: http.MethodPost, URL: server.URL, Body: []byte("{}")}

	reply, err := client.Send(t.Context(), request)

	if err != nil || reply.Status != 307 || hits.Load() != 1 {
		t.Errorf("status %d hits %d error %v", reply.Status, hits.Load(), err)
	}
}

func TestShouldSelectProxyByService(t *testing.T) {
	t.Parallel()
	for _, proxy := range []bool{false, true} {

		transport, ok := airequests.Transport(proxy).(*http.Transport)

		if !ok || (transport.Proxy != nil) != proxy || transport.IdleConnTimeout != 90*time.Second || transport.MaxIdleConns != 100 {
			t.Errorf("proxy %t: transport %#v", proxy, transport)
		}
	}
}

func TestShouldReplayPostBody(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const payload = `{"a":1}`
		var calls int
		send := roundTrip(func(request *http.Request) (*http.Response, error) {
			calls++
			body, err := io.ReadAll(request.Body)
			request.Body.Close()
			if err != nil || string(body) != payload || request.Header.Get("Content-Type") != "application/json" {
				t.Errorf("post %d: %q, %v, %v", calls, body, request.Header, err)
			}
			request.Header.Del("Content-Type")
			if calls == 1 {
				return response(409, nil, strings.NewReader("")), nil
			}
			return response(200, http.Header{"X-Test": {"ok"}}, strings.NewReader("yes")), nil
		})
		request := getRequest()
		request.Method = http.MethodPost
		request.Header = http.Header{"Content-Type": {"application/json"}}
		request.Body = []byte(payload)
		client := airequests.NewClient(send, airequests.OpenAILimits(), zeroRandom)

		reply, err := client.Send(t.Context(), request)

		if err != nil || calls != 2 || reply.Status != 200 || reply.Header.Get("X-Test") != "ok" || string(reply.Body) != "yes" {
			t.Errorf("calls %d reply %+v error %v", calls, reply, err)
		}
	})
}

func TestShouldBoundEveryBody(t *testing.T) {
	t.Parallel()
	const limit = 33554432
	body := bytes.Repeat([]byte("x"), limit+2)
	for _, tc := range []struct {
		name         string
		status, size int
	}{
		{"should accept exact limit", 200, limit}, {"should stop after probe", 503, limit + 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				reader := bytes.NewReader(body[:tc.size])
				calls := 0
				send := roundTrip(func(*http.Request) (*http.Response, error) {
					calls++
					return response(tc.status, http.Header{"Retry-After": {"7"}}, reader), nil
				})
				client := airequests.NewClient(send, airequests.OpenAILimits(), zeroRandom)
				request := getRequest()

				reply, err := client.Send(t.Context(), request)

				if calls != 1 || reader.Len() != tc.size-min(tc.size, limit+1) {
					t.Errorf("calls %d, unread bytes %d", calls, reader.Len())
				}
				if tc.status == 200 {
					if err != nil || reply.Status != 200 || !bytes.Equal(reply.Body, body[:limit]) {
						t.Errorf("status %d bytes %d err %v", reply.Status, len(reply.Body), err)
					}
					return
				}
				expectFailure(t, err, airequests.Error{Kind: airequests.Server, Message: "response body passed the cap of 33554432 bytes"})
			})
		})
	}
}

type readBody func([]byte) (int, error)

func (read readBody) Read(buffer []byte) (int, error) { return read(buffer) }

func TestShouldTimeOutTheWholeAttempt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		limits  airequests.Limits
		timeout string
	}{
		{"should stop OpenAI", airequests.OpenAILimits(), "Request timed out."},
		{"should stop Anthropic", airequests.AnthropicLimits(), "Request timed out or interrupted. This could be due to a network timeout, dropped connection, or request cancellation. See https://docs.anthropic.com/en/api/errors#long-requests for more details."},
		{"should finish in time", airequests.OpenAILimits(), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				send := roundTrip(func(request *http.Request) (*http.Response, error) {
					calls++
					start := time.Now()
					time.Sleep(90 * time.Second)
					return response(200, nil, readBody(func([]byte) (int, error) {
						if tc.timeout == "" {
							time.Sleep(29 * time.Second)
							return 0, io.EOF
						}
						<-request.Context().Done()
						if elapsed := time.Since(start); elapsed != 120*time.Second {
							t.Errorf("attempt lasted %s", elapsed)
						}
						return 0, request.Context().Err()
					})), nil
				})
				client := airequests.NewClient(send, tc.limits, zeroRandom)
				request := getRequest()

				reply, err := client.Send(t.Context(), request)

				if tc.timeout == "" {
					if err != nil || reply.Status != 200 || calls != 1 {
						t.Errorf("calls %d status %d err %v", calls, reply.Status, err)
					}
					return
				}
				if calls != 5 {
					t.Errorf("attempts = %d, want 5", calls)
				}
				expectFailure(t, err, airequests.Error{Kind: airequests.Connection, Message: tc.timeout})
			})
		})
	}
}

func TestShouldDiscardTransportSecrets(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		address   string
		calls     int
		truncated bool
	}{
		{"should discard private address", "", 5, false}, {"should discard truncated status", "", 5, true}, {"should stop at malformed address", ":%", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				request := getRequest()
				if tc.address != "" {
					request.URL = tc.address
				}
				calls := 0
				send := roundTrip(func(*http.Request) (*http.Response, error) {
					calls++
					if tc.truncated {
						return response(503, http.Header{"X-Should-Retry": {"false"}}, readBody(func([]byte) (int, error) { return 0, io.ErrUnexpectedEOF })), nil
					}
					return nil, &url.Error{URL: "private", Err: io.ErrUnexpectedEOF}
				})
				client := airequests.NewClient(send, airequests.OpenAILimits(), zeroRandom)
				start := time.Now()

				reply, err := client.Send(t.Context(), request)

				expectFailure(t, err, airequests.Error{Kind: airequests.Connection, Message: "Connection error."})
				if _, wrapped := errors.AsType[*url.Error](err); wrapped || calls != tc.calls || reply.Status != 0 || reply.Header != nil || reply.Body != nil || tc.calls == 0 && time.Since(start) != 0 {
					t.Errorf("calls %d elapsed %s reply %+v wrapped %t", calls, time.Since(start), reply, wrapped)
				}
			})
		})
	}
}

func TestShouldStopOnCallerCancellation(t *testing.T) {
	t.Parallel()
	const delay = 100 * time.Millisecond
	for _, tc := range []struct {
		name, stage string
		cause       error
		calls       int
	}{
		{"should stop before sending", "before", context.Canceled, 0},
		{"should interrupt send", "send", context.Canceled, 1},
		{"should interrupt wait", "wait", context.Canceled, 1},
		{"should honor deadline", "send", context.DeadlineExceeded, 1},
		{"should discard late body", "body", context.Canceled, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if errors.Is(tc.cause, context.DeadlineExceeded) {
					var stop context.CancelFunc
					ctx, stop = context.WithTimeout(ctx, delay)
					defer stop()
				} else if tc.stage == "before" {
					cancel()
				} else {
					time.AfterFunc(delay, cancel)
				}
				calls := 0
				send := roundTrip(func(request *http.Request) (*http.Response, error) {
					calls++
					if tc.stage == "wait" {
						return response(503, nil, strings.NewReader("")), nil
					}
					if tc.stage == "body" {
						return response(200, nil, readBody(func([]byte) (int, error) { <-ctx.Done(); return 0, io.EOF })), nil
					}
					<-request.Context().Done()
					return nil, request.Context().Err()
				})
				client := airequests.NewClient(send, airequests.OpenAILimits(), zeroRandom)
				request := getRequest()
				start := time.Now()

				_, err := client.Send(ctx, request)

				if !errors.Is(err, tc.cause) || calls != tc.calls || time.Since(start) != time.Duration(tc.calls)*delay {
					t.Errorf("calls %d elapsed %s err %v, want %d calls and %v", calls, time.Since(start), err, tc.calls, tc.cause)
				}
			})
		})
	}
}
