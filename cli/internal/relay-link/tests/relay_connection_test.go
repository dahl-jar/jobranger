package relaylinktests

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	relaylink "github.com/dahl-jar/jobranger/cli/internal/relay-link"
)

type openingResult struct {
	connection *relaylink.Connection
	err        error
}

func startOpening(ctx context.Context, address string) <-chan openingResult {
	result := make(chan openingResult, 1)
	go func() {
		connection, err := relaylink.Open(ctx, address, openingToken)
		result <- openingResult{connection, err}
	}()
	return result
}

func openingPending[T any](t *testing.T, result <-chan T) {
	t.Helper()
	synctest.Wait()
	select {
	case <-result:
		t.Fatal("operation finished early")
	default:
	}
}

func openingAt[T any](t *testing.T, result <-chan T, start time.Time, limit time.Duration) T {
	t.Helper()
	synctest.Wait()
	select {
	case answer := <-result:
		if elapsed := time.Since(start); elapsed != limit {
			t.Fatalf("elapsed %v, want %v", elapsed, limit)
		}
		return answer
	default:
		t.Fatalf("still waiting at %v", time.Since(start))
	}
	var zero T
	return zero
}

func writeSwitch(peer net.Conn, delay time.Duration) error {
	key, err := openingRequest(peer)
	if err != nil {
		return err
	}
	if delay > 0 {
		<-time.After(delay)
	}
	_, err = io.WriteString(peer, switchingProtocols(key))
	return err
}

func unansweredOpening(handshake bool, delay time.Duration) func(net.Conn) error {
	return func(peer net.Conn) error {
		if !handshake {
			if _, err := openingRequest(peer); err != nil {
				return err
			}
			return openingEOF(peer)
		}
		if err := writeSwitch(peer, delay); err != nil {
			return err
		}
		if err := expectOpeningFrame(peer, 0x81, openingHandshake); err != nil {
			return err
		}
		return openingEOF(peer)
	}
}

func TestShouldShareOpenDeadline(t *testing.T) {
	for _, stage := range []string{"HTTP", "handshake"} {
		t.Run("should time out during "+stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				address := pipePeer(t, unansweredOpening(stage == "handshake", 3*time.Second))
				start := time.Now()

				result := startOpening(t.Context(), address)
				<-time.After(15*time.Second - time.Millisecond)
				openingPending(t, result)

				<-time.After(time.Millisecond)
				answer := openingAt(t, result, start, 15*time.Second)
				requireOpeningFailure(t, answer.connection, answer.err, "relay open timed out", 0)
			})
		})
	}
}

func TestShouldCancelOpen(t *testing.T) {
	for _, stage := range []string{"HTTP", "handshake"} {
		t.Run("should cancel during "+stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				address := pipePeer(t, unansweredOpening(stage == "handshake", 0))
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				result := startOpening(ctx, address)
				openingPending(t, result)

				start := time.Now()
				cancel()

				answer := openingAt(t, result, start, 0)
				if answer.connection != nil || !errors.Is(answer.err, context.Canceled) {
					t.Fatalf("expected cancellation, got %v", answer.err)
				}
			})
		})
	}
}

func TestShouldJoinFailedOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer func() { close(release); synctest.Wait() }()
		address := handshakePeer(t, `{"error":"token"}`, func(peer net.Conn) error {
			<-release
			return openingEOF(peer)
		})
		start := time.Now()

		result := startOpening(t.Context(), address)
		<-time.After(time.Second - time.Millisecond)
		openingPending(t, result)

		<-time.After(time.Millisecond)
		synctest.Wait()
		answer := openingAt(t, result, start, time.Second)

		requireOpeningFailure(t, answer.connection, answer.err, "relay handshake failed", 0)
		if answer.err.Error() != "relay handshake failed" {
			t.Fatal("refusal text escaped")
		}
	})
}

func handshakePeer(t *testing.T, reply string, after func(net.Conn) error) string {
	t.Helper()
	return pipePeer(t, func(peer net.Conn) error {
		if err := writeSwitch(peer, 0); err != nil {
			return err
		}
		if err := answerHandshake(peer, reply); err != nil {
			return err
		}
		return after(peer)
	})
}

func readyOpening(ctx context.Context, t *testing.T, after func(net.Conn) error) *relaylink.Connection {
	t.Helper()
	address := handshakePeer(t, "{}", after)
	connection, err := relaylink.Open(ctx, address, openingToken)
	requireSuccess(t, err)
	synctest.Wait()
	return connection
}

func withholdCloseReply(peer net.Conn) error {
	if err := expectOpeningFrame(peer, 0x81, hubPing); err != nil {
		return err
	}
	if err := expectOpeningFrame(peer, 0x88, normalClose); err != nil {
		return err
	}
	return openingEOF(peer)
}

func startCallerClose(connection *relaylink.Connection) <-chan error {
	result := make(chan error, 1)
	go func() { result <- connection.Close() }()
	return result
}

func requireOpeningEnd(t *testing.T, connection *relaylink.Connection, cause error) {
	t.Helper()
	event, ok := <-connection.Events()
	if !ok || event.Kind != relaylink.Disconnected || !errors.Is(event.Err, cause) {
		t.Fatalf("unexpected terminal event %+v", event)
	}
	if _, ok := <-connection.Events(); ok {
		t.Fatal("event stream still open")
	}
}

func TestShouldLimitCloseWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		connection := readyOpening(t.Context(), t, withholdCloseReply)
		start := time.Now()

		first := startCallerClose(connection)
		<-time.After(time.Second / 2)
		second := startCallerClose(connection)

		<-time.After(time.Second/2 - time.Millisecond)
		openingPending(t, first)
		openingPending(t, second)

		<-time.After(time.Millisecond)
		for _, result := range []<-chan error{first, second} {
			requireSuccess(t, openingAt(t, result, start, time.Second))
		}
		requireOpeningEnd(t, connection, nil)
	})
}

func TestShouldInterruptBlockedTraffic(t *testing.T) {
	for _, action := range []string{"cancel", "close"} {
		t.Run("should interrupt blocked traffic on "+action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				release := make(chan struct{})
				defer func() { close(release); synctest.Wait() }()
				connection := readyOpening(ctx, t, func(peer net.Conn) error {
					<-release
					return openingEOF(peer)
				})

				start := time.Now()
				var cause error
				var limit time.Duration
				if action == "cancel" {
					cancel()
					synctest.Wait()
					cause = context.Canceled
				} else {
					limit = time.Second
				}

				result := startCallerClose(connection)
				if limit > 0 {
					<-time.After(limit - time.Millisecond)
					openingPending(t, result)
					<-time.After(time.Millisecond)
				}

				err := openingAt(t, result, start, limit)
				if !errors.Is(err, cause) {
					t.Fatalf("Close returned %v, want %v", err, cause)
				}
				requireOpeningEnd(t, connection, cause)
			})
		})
	}
}

func TestShouldKeepCallerClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		connection := readyOpening(ctx, t, withholdCloseReply)

		result := startCallerClose(connection)
		openingPending(t, result)

		start := time.Now()
		cancel()

		requireSuccess(t, openingAt(t, result, start, 0))
		requireOpeningEnd(t, connection, nil)
	})
}
