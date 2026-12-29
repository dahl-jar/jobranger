package relaylinktests

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http/httptrace"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	relaylink "github.com/dahl-jar/jobranger/cli/internal/relay-link"
)

const (
	maskedInput  = "\x81\x80\x00\x00\x00\x00"
	silentReason = "relay silent"
)

type trafficPeer struct {
	*relaylink.Connection
	t     *testing.T
	wire  net.Conn
	start time.Time
}

func withTraffic(t *testing.T, run func(trafficPeer)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		run(openTraffic(t))
	})
}

func openTraffic(t *testing.T) trafficPeer {
	t.Helper()
	ready := make(chan net.Conn, 1)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	connection := readyOpening(ctx, t, func(wire net.Conn) error {
		ready <- wire
		<-t.Context().Done()
		return nil
	})
	t.Cleanup(func() { connection.Close() })
	peer := trafficPeer{connection, t, <-ready, time.Now()}
	peer.expect(0x81, hubPing)
	peer.at(0)
	return peer
}

func (peer trafficPeer) at(elapsed time.Duration) {
	peer.t.Helper()
	synctest.Wait()
	if got := time.Since(peer.start); got != elapsed {
		peer.t.Fatalf("elapsed %v, want %v", got, elapsed)
	}
}

func (peer trafficPeer) advance(elapsed time.Duration) {
	peer.t.Helper()
	if remaining := elapsed - time.Since(peer.start); remaining > 0 {
		<-time.After(remaining)
	}
	peer.at(elapsed)
}

func (peer trafficPeer) expect(first byte, payload string) {
	peer.t.Helper()
	requireSuccess(peer.t, expectOpeningFrame(peer.wire, first, payload))
}

func (peer trafficPeer) write(frame []byte) {
	peer.t.Helper()
	if _, err := peer.wire.Write(frame); err != nil {
		peer.t.Fatal(err)
	}
	synctest.Wait()
}

func (peer trafficPeer) frame(first byte, payload string) {
	peer.t.Helper()
	peer.write(serverMessage(first, []byte(payload)))
}

func (peer trafficPeer) ping() {
	peer.t.Helper()
	peer.frame(0x89, "abc")
	peer.expect(0x8a, "abc")
}

func trafficEvent(t *testing.T, connection *relaylink.Connection, kind relaylink.EventKind) relaylink.Event {
	t.Helper()
	select {
	case event, ok := <-connection.Events():
		if !ok || event.Kind != kind {
			t.Fatalf("event %d (%v), want %d", event.Kind, event.Err, kind)
		}
		return event
	case <-time.After(5 * time.Second):
		t.Fatalf("missing event %d", kind)
	}
	return relaylink.Event{}
}

func (peer trafficPeer) received(want string) {
	peer.t.Helper()
	if got := trafficEvent(peer.t, peer.Connection, relaylink.Received); string(got.Envelope) != want {
		peer.t.Fatalf("received %q, want %q", got.Envelope, want)
	}
}

func wantTrafficError(t *testing.T, err error, reason string) {
	t.Helper()
	if reason == "" {
		if err != nil {
			t.Fatalf("unexpected error %v", err)
		}
		return
	}
	failure, ok := errors.AsType[*relaylink.UnavailableError](err)
	if !ok || failure.Reason != reason || failure.RetryAfter != 0 || err.Error() != reason {
		t.Fatalf("got %T %v, want unavailable %q without retry", err, err, reason)
	}
}

func (peer trafficPeer) disconnected(reason string) {
	peer.t.Helper()
	event := trafficEvent(peer.t, peer.Connection, relaylink.Disconnected)
	wantTrafficError(peer.t, event.Err, reason)
	if extra, ok := <-peer.Events(); ok {
		peer.t.Fatalf("event %d after disconnect", extra.Kind)
	}
}

func (peer trafficPeer) beginClose() <-chan error {
	peer.t.Helper()
	result := startCallerClose(peer.Connection)
	peer.expect(0x88, normalClose)
	return result
}

func (peer trafficPeer) end() {
	peer.t.Helper()
	result := peer.beginClose()
	peer.frame(0x88, normalClose)
	wantTrafficError(peer.t, <-result, "")
	peer.disconnected("")
}

func receiveRecord(argument string) string {
	return `{"type":1,"target":"Receive","arguments":[` + argument + "]}\x1e"
}

func TestShouldAnswerBetweenFragments(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		record := receiveRecord(`{"a":1}`)
		split := strings.Index(record, "1}")

		peer.frame(0x01, record[:split])
		peer.ping()
		peer.frame(0x80, record[split:])

		peer.received(`{"a":1}`)
		peer.at(0)
		peer.end()
	})
}

func (peer trafficPeer) stillLive() {
	peer.t.Helper()
	openingPending(peer.t, peer.Events())
}

func TestShouldPingBeforeSilence(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		peer.advance(10 * time.Second)
		peer.ping()

		peer.advance(15*time.Second - time.Millisecond)
		pending := make(chan struct{})
		go func() {
			if err := expectOpeningFrame(peer.wire, 0x81, hubPing); err != nil {
				peer.t.Error(err)
			}
			close(pending)
		}()
		openingPending(peer.t, pending)

		peer.advance(15 * time.Second)
		<-pending
		peer.at(15 * time.Second)

		peer.advance(20 * time.Second)
		peer.ping()

		peer.advance(30*time.Second - time.Millisecond)
		peer.stillLive()

		peer.advance(30 * time.Second)
		peer.disconnected(silentReason)
		peer.expect(0x88, normalClose)
		wantTrafficError(peer.t, peer.Close(), silentReason)
		peer.at(30 * time.Second)
	})
}

func TestShouldReportBeforeDrain(t *testing.T) {
	for _, tc := range []struct {
		reason    string
		detection time.Duration
	}{{"masked server frame", 15 * time.Second}, {silentReason, 30 * time.Second}} {
		t.Run("should report "+tc.reason+" before closing", func(t *testing.T) {
			withTraffic(t, func(peer trafficPeer) {
				peer.advance(tc.detection - time.Millisecond)
				peer.stillLive()

				peer.advance(tc.detection)
				if tc.detection == 15*time.Second {
					peer.write([]byte(maskedInput))
				}

				peer.disconnected(tc.reason)
				peer.at(tc.detection)

				joined := startCallerClose(peer.Connection)
				peer.advance(tc.detection + time.Second - time.Millisecond)
				openingPending(peer.t, joined)

				wantTrafficError(peer.t, <-joined, tc.reason)
				peer.at(tc.detection + time.Second)
			})
		})
	}
}

func TestShouldAnswerDuringClose(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		result := peer.beginClose()

		peer.advance(time.Second - time.Millisecond)
		peer.ping()

		peer.frame(0x88, normalClose)

		wantTrafficError(peer.t, <-result, "")
		peer.disconnected("")
		peer.at(time.Second - time.Millisecond)
	})
}

func TestShouldAcceptEOFAfterClose(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		result := peer.beginClose()

		peer.wire.Close()

		wantTrafficError(peer.t, <-result, "")
		peer.disconnected("")
		peer.at(0)
	})
}

func TestShouldReportInboundLimit(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		const limit = 65536
		for _, size := range []int{limit, limit + 1} {
			argument := `"` + strings.Repeat("x", size-len(receiveRecord(`""`))) + `"`
			record := receiveRecord(argument)

			peer.frame(0x01, record[:size/2])
			peer.frame(0x80, record[size/2:])

			if size == limit {
				peer.received(argument)
			}
		}

		peer.expect(0x88, "\x03\xf1")
		const reason = "relay message exceeds 65536 bytes"
		peer.disconnected(reason)
		wantTrafficError(peer.t, peer.Close(), reason)
	})
}

func TestShouldNameBrokenInput(t *testing.T) {
	for _, tc := range []struct {
		frame  []byte
		reason string
	}{
		{serverMessage(0x81, []byte("{\x1e")), "invalid hub JSON"},
		{serverMessage(0x81, []byte(`{"type":1,"arguments":[]}`+"\x1e")), "missing target"},
		{[]byte(maskedInput), "masked server frame"},
	} {
		t.Run("should disconnect with "+tc.reason, func(t *testing.T) {
			withTraffic(t, func(peer trafficPeer) {
				peer.write(tc.frame)

				peer.disconnected(tc.reason)
				peer.expect(0x88, "\x03\xea")
				wantTrafficError(peer.t, peer.Close(), tc.reason)
			})
		})
	}
}

func TestShouldAcceptResetAfterClose(t *testing.T) {
	ping := make(chan struct{})
	address := servePeer(t, switchingProtocols, func(peer net.Conn) error {
		if err := answerHandshake(peer, "{}"); err != nil {
			return err
		}
		if err := expectOpeningFrame(peer, 0x81, hubPing); err != nil {
			return err
		}
		close(ping)
		if err := expectOpeningFrame(peer, 0x88, normalClose); err != nil {
			return err
		}
		raw := peer.(*tls.Conn).NetConn().(*net.TCPConn)
		if err := raw.SetLinger(0); err != nil {
			return err
		}
		return raw.Close()
	})
	requireOpeningSuccess(t, address, ping)
}

func TestShouldAcceptFailedCloseWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var client net.Conn
		trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { client = info.Conn }}
		connection := readyOpening(httptrace.WithClientTrace(t.Context(), trace), t, func(peer net.Conn) error {
			if err := expectOpeningFrame(peer, 0x81, hubPing); err != nil {
				return err
			}
			return openingEOF(peer)
		})
		requireSuccess(t, client.SetWriteDeadline(time.Now()))
		start := time.Now()

		result := startCallerClose(connection)

		requireSuccess(t, openingAt(t, result, start, 0))
		requireOpeningEnd(t, connection, nil)
	})
}
