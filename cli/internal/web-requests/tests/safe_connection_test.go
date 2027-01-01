package webrequeststests

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const headerLimit = 64 << 10

func TestShouldUseDirectHTTP1(t *testing.T) {
	t.Parallel()

	transport, ok := webrequests.SafeTransport().(*http.Transport)

	if !ok || transport.Proxy != nil || transport.Protocols == nil || !transport.Protocols.HTTP1() || transport.Protocols.HTTP2() || !transport.DisableKeepAlives {
		t.Errorf("expected direct HTTP/1 only, got %+v", transport)
	}
}

func TestShouldRefuseLoopback(t *testing.T) {
	t.Parallel()
	for _, scheme := range []string{"http", "https"} {
		t.Run("should refuse "+scheme, func(t *testing.T) {
			t.Parallel()

			err := wireFailure(t, webrequests.SafeTransport(), scheme+"://127.0.0.1/")

			if _, ok := errors.AsType[*webrequests.RefusedError](err); !ok {
				t.Errorf("expected loopback refusal, got %v", err)
			}
		})
	}
}

func TestShouldVerifyOriginalHost(t *testing.T) {
	t.Parallel()
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	names := make(chan string, 1)
	server.TLS = &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) { names <- hello.ServerName; return nil, nil }}
	server.StartTLS()
	defer server.Close()
	transport := localTransport(t, publicAnswer, func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	})

	err := wireFailure(t, transport, "https://jobs.example.test/")

	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); !ok || len(names) != 1 || <-names != jobsHost {
		t.Errorf("expected certificate rejection for %s, got %v", jobsHost, err)
	}
}

func TestShouldReturnLastDialFailure(t *testing.T) {
	t.Parallel()
	attempts := 0
	transport := localTransport(t, []netip.Addr{publicAnswer[0], netip.MustParseAddr("1.1.1.1")}, func(context.Context, string, string) (net.Conn, error) {
		attempts++
		if attempts == 1 {
			return nil, syscall.ECONNREFUSED
		}
		return nil, syscall.ENETUNREACH
	})

	err := wireFailure(t, transport, jobsURL)

	if !errors.Is(err, syscall.ENETUNREACH) {
		t.Errorf("expected last dial failure, got %v", err)
	}
}

func TestShouldStopOnCallerCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	transport := localTransport(t, publicAnswer, func(context.Context, string, string) (net.Conn, error) { cancel(); return nil, syscall.ECONNREFUSED })
	direct, ok := transport.(*http.Transport)
	if !ok {
		t.Fatal("expected HTTP transport")
	}

	_, err := direct.DialContext(ctx, "tcp", jobsHost+":80")

	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected caller cancellation, got %v", err)
	}
}

func TestShouldBoundConnectionTime(t *testing.T) {
	t.Parallel()
	for _, phase := range []string{"dns lookup", "connect"} {
		t.Run("should bound "+phase, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				transport := webrequests.GuardedTransport(func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
					if phase == "dns lookup" {
						<-ctx.Done()
						return nil, ctx.Err()
					}
					time.Sleep(12 * time.Second)
					return publicAnswer, nil
				}, func(ctx context.Context, _, _ string) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() })
				start := time.Now()

				err := wireFailure(t, transport, jobsURL)

				if !errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), phase+": ") || time.Since(start) != 30*time.Second {
					t.Errorf("expected %s timeout at 30s, got %v at %v", phase, err, time.Since(start))
				}
			})
		})
	}
}

func TestShouldBoundTLSHandshake(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		transport := localTransport(t, publicAnswer, func(context.Context, string, string) (net.Conn, error) {
			time.Sleep(12 * time.Second)
			return pipePeer(t, func(peer net.Conn) {
				buffer := make([]byte, 65536)
				if _, err := peer.Read(buffer); err != nil {
					return
				}
				for _, fragment := range []byte{22, 3, 3} {
					time.Sleep(20 * time.Second)
					if _, err := peer.Write([]byte{fragment}); err != nil {
						return
					}
				}
			}), nil
		})
		start := time.Now()

		err := wireFailure(t, transport, "https://jobs.example.test/")

		if failure, ok := errors.AsType[net.Error](err); !ok || !failure.Timeout() || time.Since(start) != 42*time.Second {
			t.Errorf("expected TLS timeout at 42s, got %v at %v", err, time.Since(start))
		}
	})
}

func TestShouldRestartReadDeadline(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		transport := pipeReply(t, func(peer net.Conn) {
			io.WriteString(peer, "HTTP/1.1 200 OK\r\nContent-Length: 3\r\n\r\n")
			for _, letter := range []byte("abc") {
				time.Sleep(29 * time.Second)
				peer.Write([]byte{letter})
			}
		})

		body, _, _ := readReply(t, transport)

		if string(body) != "abc" {
			t.Errorf("expected abc, got %q", body)
		}
	})
}

func TestShouldStopAfterThirtySilentSeconds(t *testing.T) {
	t.Parallel()
	for phase, seconds := range map[string]time.Duration{"headers": 30, "body": 37} {
		t.Run("should stop waiting for "+phase, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				transport := pipeReply(t, func(peer net.Conn) {
					if phase == "body" {
						time.Sleep(7 * time.Second)
						io.WriteString(peer, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\na")
					}
					io.Copy(io.Discard, peer)
				})
				start := time.Now()

				response, err := transport.RoundTrip(wireRequest(t, jobsURL))
				if err == nil {
					defer response.Body.Close()
					_, err = io.ReadAll(response.Body)
				}

				if !errors.Is(err, os.ErrDeadlineExceeded) || time.Since(start) != seconds*time.Second {
					t.Errorf("expected timeout at %ds, got %v at %v", seconds, err, time.Since(start))
				}
			})
		})
	}
}

func TestShouldLimitResponseHeaders(t *testing.T) {
	t.Parallel()
	for size, name := range map[int]string{
		headerLimit:     "should accept the header at the limit",
		headerLimit + 1: "should reject the header over the limit",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			prefix := "HTTP/1.1 204 No Content\r\nX-Fill: "
			transport := pipeReply(t, func(peer net.Conn) { io.WriteString(peer, prefix+strings.Repeat("x", size-len(prefix)-4)+"\r\n\r\n") })

			response, err := transport.RoundTrip(wireRequest(t, jobsURL))

			if response != nil {
				defer response.Body.Close()
			}
			if size == headerLimit {
				if err != nil || response.StatusCode != http.StatusNoContent {
					t.Errorf("expected 204, got %v: %v", response, err)
				}
			} else if response != nil || err == nil || !strings.Contains(err.Error(), "header") {
				t.Errorf("expected header error, got %v: %v", response, err)
			}
		})
	}
}

func gzipReply(member []byte) func(net.Conn) {
	return func(peer net.Conn) {
		fmt.Fprintf(peer, "HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: %d\r\n\r\n%s", len(member), member)
	}
}

func TestShouldDecodeGzip(t *testing.T) {
	t.Parallel()
	transport := pipeReply(t, gzipReply(compressed(t, "abc")))

	body, uncompressed, length := readReply(t, transport)

	if string(body) != "abc" || !uncompressed || length != -1 {
		t.Errorf("expected decoded abc, got %q, uncompressed %t length %d", body, uncompressed, length)
	}
}

func TestShouldLimitBrokenGzipRetries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		cut        bool
		limit      int64
		wantSends  []time.Duration
		tooLarge   bool
	}{
		{"should retry cut gzip", "abc", true, 0, []time.Duration{0, 10 * time.Second}, false},
		{"should retry corrupt gzip", "abc", false, 0, []time.Duration{0, 10 * time.Second}, false},
		{"should reject oversized cut gzip without retry", "abcd", true, 3, []time.Duration{0}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				member := compressed(t, tc.body)
				if tc.cut {
					member = member[:len(member)-1]
				} else {
					member[len(member)-1] ^= 1
				}
				start := time.Now()
				var sends []time.Duration
				client := webrequests.NewClient(pipeReply(t, func(peer net.Conn) { sends = append(sends, time.Since(start)); gzipReply(member)(peer) }))

				response, err := client.Get(t.Context(), webrequests.Request{URL: jobsURL, MaxAttempts: 2, MaxBody: tc.limit})

				if err == nil || len(response.Body) != 0 || !slices.Equal(sends, tc.wantSends) ||
					errors.Is(err, webrequests.ErrBodyTooLarge) != tc.tooLarge {
					t.Errorf("want sends %v, tooLarge %t, got %v, %q: %v", tc.wantSends, tc.tooLarge, sends, response.Body, err)
				}
			})
		})
	}
}

func TestShouldLeaveRefusedHostUnpenalized(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		lookups, opens := 0, 0
		client := webrequests.NewClient(webrequests.GuardedTransport(func(context.Context, string, string) ([]netip.Addr, error) {
			lookups++
			if lookups == 1 {
				return []netip.Addr{publicAnswer[0], netip.IPv6Loopback()}, nil
			}
			return publicAnswer, nil
		}, func(context.Context, string, string) (net.Conn, error) {
			opens++
			return httpPeer(t, jobsHost, func(peer net.Conn) { io.WriteString(peer, noContent) }), nil
		}))
		request := webrequests.Request{URL: jobsURL, MaxAttempts: 2}
		start := time.Now()

		_, err := client.Get(t.Context(), request)

		if _, ok := errors.AsType[*webrequests.RefusedError](err); !ok || lookups != 1 || opens != 0 {
			t.Fatalf("expected refusal, got %d lookups, %d opens: %v", lookups, opens, err)
		}

		response, err := client.Get(t.Context(), request)

		if err != nil || response.Status != http.StatusNoContent || time.Since(start) >= 10*time.Second {
			t.Errorf("expected 204 before 10s, got %d at %v: %v", response.Status, time.Since(start), err)
		}
	})
}

func TestShouldRefusePrivateRedirect(t *testing.T) {
	t.Parallel()
	opens := 0
	transport := localTransport(t, publicAnswer, func(_ context.Context, _, endpoint string) (net.Conn, error) {
		opens++
		if endpoint != "8.8.8.8:80" {
			return nil, syscall.ECONNREFUSED
		}
		return httpPeer(t, jobsHost, func(peer net.Conn) {
			io.WriteString(peer, "HTTP/1.1 302 Found\r\nLocation: http://192.168.1.1/\r\nContent-Length: 0\r\n\r\n")
		}), nil
	})
	client := webrequests.NewClient(transport)

	_, err := client.Get(t.Context(), webrequests.Request{URL: jobsURL, MaxAttempts: 1})

	requireRefusal(t, err, "private address host=192.168.1.1")
	if opens != 1 {
		t.Fatalf("expected only the public connection, got %d", opens)
	}
}

func TestShouldEnforceDefaultGzipLimit(t *testing.T) {
	t.Parallel()
	for size, name := range map[int]string{
		bodyLimit:     "should accept the decoded body at the limit",
		bodyLimit + 1: "should reject the decoded body over the limit",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := strings.Repeat("a", size)
			reply := gzipReply(compressed(t, text))
			sends := 0
			client := webrequests.NewClient(pipeReply(t, func(peer net.Conn) { sends++; reply(peer) }))

			response, err := client.Get(t.Context(), webrequests.Request{URL: jobsURL})

			if sends != 1 {
				t.Fatalf("got %d sends", sends)
			}
			if size == bodyLimit {
				requireAll(t, err)
				if string(response.Body) != text {
					t.Errorf("wrong body of length %d", len(response.Body))
				}
			} else if !errors.Is(err, webrequests.ErrBodyTooLarge) || len(response.Body) != 0 {
				t.Errorf("got %d bytes: %v", len(response.Body), err)
			}
		})
	}
}
