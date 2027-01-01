package webrequeststests

import (
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const bodyLimit = 10 << 20

func TestShouldRestartAtOriginalURL(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		client := history.client(func(index int, request *http.Request) (*http.Response, error) {
			if request.URL.String() == firstURL {
				return redirect(302, secondURL), nil
			}
			if index == 1 {
				return answer(503, ""), nil
			}
			return answer(200, "ok"), nil
		})

		response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

		requireAll(t, err)
		history.check(t, 0, 0, 0, 10)
		if response.URL.String() != secondURL || string(response.Body) != "ok" {
			t.Fatalf("response %+v", response)
		}
	})
}

func TestShouldLimitEveryRedirect(t *testing.T) {
	t.Parallel()
	for last, name := range map[int]string{200: "should accept five redirects", 302: "should refuse a sixth redirect"} {
		timedCase(t, name, func(t *testing.T, history *visits) {
			t.Helper()
			client := history.client(func(index int, _ *http.Request) (*http.Response, error) {
				if index >= 5 {
					return redirect(last, "/z"), nil
				}
				return redirect([]int{301, 302, 303, 307, 308}[index], "../y"), nil
			})

			response, err := client.Get(t.Context(), webrequests.Request{URL: "https://www.finn.no/x"})

			history.check(t, 0, 2, 4, 6, 8, 10)
			if last == 302 {
				requireRefusal(t, err, "more than 5 redirects host=www.finn.no")
				return
			}
			requireAll(t, err)
			if response.URL.Path != "/y" || response.Status != 200 {
				t.Fatalf("response %+v", response)
			}
		})
	}
}

func TestShouldRestoreOriginalHeaders(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		targets := []string{"https://sub.a.test", "http://a.test", "https://a.test:444", "https://A.test:443"}
		var history visits
		client := history.client(func(index int, _ *http.Request) (*http.Response, error) {
			if index < len(targets) {
				return redirect(302, targets[index]), nil
			}
			return answer(200, "ok"), nil
		})
		headers := http.Header{"Authorization": {"Bearer sample"}, "If-Modified-Since": {"Sat, 01 Jan 2000 00:00:05 GMT"}, "X-Extra": {"one", "two"}}

		_, err := client.Get(t.Context(), webrequests.Request{URL: firstURL, Header: headers})

		requireAll(t, err)
		history.check(t, 0, 0, 0, 1, 2)
		for i, request := range history.requests {
			if request.Method != http.MethodGet || request.UserAgent() != "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/127.0.0.0 Safari/537.36" {
				t.Fatalf("hop %d: %v", i, request)
			}
			for name, values := range headers {
				if i != 0 && i != 4 {
					values = nil
				}
				if !slices.Equal(request.Header.Values(name), values) {
					t.Fatalf("hop %d: %v", i, request.Header)
				}
			}
		}
	})
}

func TestShouldRecognizeEquivalentOrigins(t *testing.T) {
	t.Parallel()
	original := &url.URL{Scheme: "http", Host: "A.test", Path: "/x"}
	defaultPort := &url.URL{Scheme: "http", Host: "a.test:80", Path: "/y"}
	otherPort := &url.URL{Scheme: "http", Host: "a.test:81"}

	sameDefault := webrequests.SameOrigin(original, defaultPort)
	sameOther := webrequests.SameOrigin(original, otherPort)

	if !sameDefault || sameOther {
		t.Fatal("only port 80 is equivalent")
	}
}

func TestShouldReturnUnfollowedStatuses(t *testing.T) {
	t.Parallel()
	for status, location := range map[int]string{300: "/y", 304: "/y", 302: ""} {
		t.Run("should return "+http.StatusText(status)+" without following", func(t *testing.T) {
			t.Parallel()
			var history visits
			client := history.client(func(int, *http.Request) (*http.Response, error) {
				if location == "" {
					return answer(status, "ok"), nil
				}
				return redirect(status, location), nil
			})

			response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

			requireAll(t, err)
			if len(history.starts) != 1 || response.Status != status || response.URL.String() != firstURL || string(response.Body) != "ok" {
				t.Fatalf("response %+v after %d sends", response, len(history.starts))
			}
		})
	}
}

func TestShouldCloseBodiesBeforeNextSend(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		var previous *pageBody
		var redirectReads int
		client := history.client(func(index int, _ *http.Request) (*http.Response, error) {
			if previous != nil && !previous.closed {
				t.Fatalf("body open at send %d", index)
			}
			response := redirect([]int{302, 503, 200}[index], "/y")
			previous = &pageBody{read: func([]byte) (int, error) {
				if index == 0 {
					redirectReads++
					return 0, io.ErrUnexpectedEOF
				}
				return 0, io.EOF
			}}
			response.Body = previous
			return response, nil
		})

		_, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

		requireAll(t, err)
		if len(history.starts) != 3 || redirectReads != 0 || !previous.closed {
			t.Fatalf("starts %v, redirect reads %d, final body %v", history.starts, redirectReads, previous)
		}
	})
}

func (history *visits) shortLengthClient(body string) *webrequests.Client {
	return history.client(func(int, *http.Request) (*http.Response, error) {
		response := answer(200, body)
		response.ContentLength = 1
		return response, nil
	})
}

func TestShouldAcceptExactBody(t *testing.T) {
	t.Parallel()
	var history visits
	client := history.shortLengthClient("abc")

	response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL, MaxBody: 3})

	requireAll(t, err)
	if string(response.Body) != "abc" || len(history.starts) != 1 {
		t.Fatalf("body %q after %d sends", response.Body, len(history.starts))
	}
}

func TestShouldBoundDecodedBytes(t *testing.T) {
	t.Parallel()
	var history visits
	client := history.shortLengthClient("abcd")

	response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL, MaxBody: 3})

	requireOverflow(t, &history, response, err)
}

func TestShouldRejectOversizedRetryBody(t *testing.T) {
	t.Parallel()
	var history visits
	client := history.client(func(int, *http.Request) (*http.Response, error) {
		return answer(503, strings.Repeat("x", bodyLimit+1)), nil
	})

	response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

	requireOverflow(t, &history, response, err)
}

func TestShouldRestartDeadlineAfterWait(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var history visits
		client := history.client(slowRedirect)
		before := time.Now()

		response, err := client.Get(t.Context(), webrequests.Request{URL: firstURL})

		requireAll(t, err)
		if string(response.Body) != "ok" || time.Since(before) != 538*time.Second {
			t.Fatalf("response %+v after %s", response, time.Since(before))
		}
	})
}

func slowRedirect(index int, _ *http.Request) (*http.Response, error) {
	if index == 0 {
		return delayed(429, "300"), nil
	}
	time.Sleep(119 * time.Second)
	if index == 1 {
		return redirect(302, "/y"), nil
	}
	return answer(200, "ok"), nil
}

func TestShouldEscapeQueryBytes(t *testing.T) {
	t.Parallel()
	const target = "/jobb?by=Tromsø&tittel=Java utvikler&x=%2f+a"
	var history visits
	client := history.recoverAfter(func() (*http.Response, error) { return redirect(302, target), nil })

	_, err := client.Get(t.Context(), webrequests.Request{URL: "https://a.test" + target})

	requireAll(t, err)
	if len(history.requests) != 2 {
		t.Fatalf("expected a request and a redirect, got %d requests", len(history.requests))
	}
	for i, request := range history.requests {
		if request.URL.RawQuery != "by=Troms%C3%B8&tittel=Java%20utvikler&x=%2f+a" {
			t.Errorf("hop %d sent query %q", i, request.URL.RawQuery)
		}
	}
}
