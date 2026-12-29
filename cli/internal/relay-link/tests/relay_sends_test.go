package relaylinktests

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	relaylink "github.com/dahl-jar/jobranger/cli/internal/relay-link"
)

func (peer trafficPeer) sendAsync(ctx context.Context, argument string) <-chan error {
	result := make(chan error, 1)
	go func() { result <- peer.Send(ctx, []byte(argument)) }()
	synctest.Wait()
	return result
}

func (peer trafficPeer) invocation(id, argument string) {
	peer.t.Helper()
	peer.expect(0x81, `{"type":1,"invocationId":"`+id+`","target":"Send","arguments":[`+argument+"]}\x1e")
}

func (peer trafficPeer) reply(id, field string) {
	peer.t.Helper()
	peer.frame(0x81, `{"type":3,"invocationId":"`+id+`",`+field+"}\x1e")
}

const successField = `"result":null`

func (peer trafficPeer) successfulSend(id string) {
	peer.t.Helper()
	result := peer.sendAsync(peer.t.Context(), "{}")
	peer.invocation(id, "{}")
	peer.reply(id, successField)
	wantTrafficError(peer.t, <-result, "")
}

func wantInvalidEnvelope(t *testing.T, err error) {
	t.Helper()
	refusal, ok := errors.AsType[*relaylink.RefusedError](err)
	if !ok || refusal.Code != "invalid_envelope" || err.Error() != "relay refused send" {
		t.Fatalf("refusal %#v, want invalid_envelope without remote text", err)
	}
}

func TestShouldCompleteOnlyMatchingSend(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		first := peer.sendAsync(peer.t.Context(), "1")
		peer.invocation("1", "1")

		peer.reply("9", successField)
		openingPending(peer.t, first)

		peer.reply("1", `"error":"HubException: old HubException: invalid\u005fenvelope"`)
		wantInvalidEnvelope(peer.t, <-first)

		second := peer.sendAsync(peer.t.Context(), "2")
		peer.invocation("2", "2")
		peer.reply("2", `"error":"HubException: a+b&c"`)
		wantTrafficError(peer.t, <-second, "relay send failed")

		third := peer.sendAsync(peer.t.Context(), "3")
		peer.invocation("3", "3")
		peer.reply("3", `"error":"HubException: invalid_envelope"`)
		wantInvalidEnvelope(peer.t, <-third)

		peer.successfulSend("4")
		peer.at(0)
		peer.end()
	})
}

func TestShouldReleaseCancelledSend(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		firstContext, cancelFirst := context.WithCancel(peer.t.Context())
		defer cancelFirst()

		first := peer.sendAsync(firstContext, "1")
		peer.invocation("1", "1")

		secondContext, cancelSecond := context.WithCancel(peer.t.Context())
		defer cancelSecond()
		second := peer.sendAsync(secondContext, "2")
		openingPending(peer.t, second)

		cancelSecond()
		if err := <-second; !errors.Is(err, context.Canceled) {
			peer.t.Fatalf("waiting send: %v, want cancellation", err)
		}
		openingPending(peer.t, first)

		cancelFirst()
		if err := <-first; !errors.Is(err, context.Canceled) {
			peer.t.Fatalf("first send: %v, want cancellation", err)
		}

		third := peer.sendAsync(peer.t.Context(), "3")
		peer.invocation("2", "3")
		peer.reply("1", successField)
		openingPending(peer.t, third)

		peer.reply("2", successField)
		wantTrafficError(peer.t, <-third, "")
		peer.at(0)
		peer.end()
	})
}

func (peer trafficPeer) expired(result <-chan error, deadline time.Duration) {
	peer.t.Helper()
	peer.advance(deadline - time.Millisecond)
	openingPending(peer.t, result)
	wantTrafficError(peer.t, <-result, "relay send timed out")
	peer.at(deadline)
}

func TestShouldExpireUnansweredSend(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		first := peer.sendAsync(peer.t.Context(), "1")
		peer.invocation("1", "1")

		peer.advance(15 * time.Second)
		peer.expect(0x81, hubPing)
		peer.frame(0x81, hubPing)

		peer.expired(first, 30*time.Second)
		peer.expect(0x81, hubPing)

		peer.successfulSend("2")
		peer.end()
	})
}

func TestShouldChargeAdmissionWait(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		first := peer.sendAsync(peer.t.Context(), "1")
		peer.invocation("1", "1")

		peer.advance(5 * time.Second)
		second := peer.sendAsync(peer.t.Context(), "2")

		peer.advance(15 * time.Second)
		peer.expect(0x81, hubPing)
		peer.frame(0x81, hubPing)

		peer.advance(20 * time.Second)
		openingPending(peer.t, second)

		peer.reply("1", successField)
		wantTrafficError(peer.t, <-first, "")
		peer.invocation("2", "2")
		peer.at(20 * time.Second)

		peer.expired(second, 35*time.Second)
		peer.expect(0x81, hubPing)
		peer.end()
	})
}

func TestShouldKeepOversizeSendOffWire(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		argument := `"` + strings.Repeat("x", 65534) + `"`

		err := peer.Send(peer.t.Context(), []byte(argument))

		if !errors.Is(err, relaylink.ErrMessageTooLarge) || err.Error() != "relay message exceeds 65536 bytes" {
			peer.t.Fatalf("oversize: %v, want size sentinel", err)
		}

		ctx, cancel := context.WithTimeout(peer.t.Context(), peerLimit)
		defer cancel()
		err = peer.Send(ctx, []byte{0xff})
		if !errors.Is(err, relaylink.ErrInvalidText) || err.Error() != "relay message is not valid UTF-8" {
			peer.t.Fatalf("invalid text: %v, want UTF-8 sentinel", err)
		}

		peer.successfulSend("1")
		peer.at(0)
		peer.end()
	})
}

func TestShouldRejectSendAfterClose(t *testing.T) {
	t.Run("should reject sends while awaiting the close reply", func(t *testing.T) {
		withTraffic(t, func(peer trafficPeer) {
			result := peer.beginClose()

			wantTrafficError(peer.t, peer.Send(peer.t.Context(), []byte("{}")), "relay disconnected")
			peer.at(0)

			peer.frame(0x88, normalClose)
			wantTrafficError(peer.t, <-result, "")
			peer.disconnected("")
		})
	})

	t.Run("should report silence on later sends", func(t *testing.T) {
		withTraffic(t, func(peer trafficPeer) {
			peer.advance(15 * time.Second)
			peer.expect(0x81, hubPing)

			peer.advance(30 * time.Second)
			peer.expect(0x88, normalClose)
			wantTrafficError(peer.t, peer.Close(), silentReason)
			peer.disconnected(silentReason)

			wantTrafficError(peer.t, peer.Send(peer.t.Context(), []byte("{}")), silentReason)
			peer.at(30 * time.Second)
		})
	})
}
