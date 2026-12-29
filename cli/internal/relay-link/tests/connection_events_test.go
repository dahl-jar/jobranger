package relaylinktests

import (
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"

	relaylink "github.com/dahl-jar/jobranger/cli/internal/relay-link"
)

const (
	queueLimit    = 512
	pairedID      = "AAECAwQFBgcICQoLDA0ODw"
	emptySessions = `{"type":1,"target":"SessionsClosed","arguments":[{"sids":[]}]}` + "\x1e"
	replacedEvent = `{"type":1,"target":"Replaced","arguments":[]}` + "\x1e"
)

func TestShouldFilterSessionIDs(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		records := []string{
			`{"type":1,"target":"Presence","arguments":[{}]}`,
			`{"type":99}`,
			`{"type":1,"target":"Unknown","arguments":[]}`,
		}
		mixed := `{"type":1,"target":"SessionsClosed","arguments":[{"sids":[null,"AAECAwQFBgcICQoLDA0ODw==","AAECAwQFBgcICQoLDA0ODx","YQ","AAECAwQF\nBgcICQoLDA0ODw","AAECAwQFBgcICQoLDA0ODw","AAECAwQFBgcICQoLDA0ODw"]}]}`

		peer.frame(0x81, strings.Join(records, "\x1e")+"\x1e"+emptySessions+mixed+"\x1e"+receiveRecord("1"))

		event := trafficEvent(peer.t, peer.Connection, relaylink.SessionsClosed)
		if !slices.Equal(event.SessionIDs, []string{pairedID, pairedID}) {
			peer.t.Fatalf("session IDs %q, want two valid duplicates", event.SessionIDs)
		}
		peer.received("1")
		peer.end()
	})
}

func (peer trafficPeer) fillEvents(count int) {
	peer.t.Helper()
	var records strings.Builder
	for i := range count {
		records.WriteString(receiveRecord(strconv.Itoa(i)))
	}
	peer.frame(0x81, records.String())
}

func (peer trafficPeer) readEvents(count int) {
	peer.t.Helper()
	for i := range count {
		peer.received(strconv.Itoa(i))
	}
}

func TestShouldDeliverBurstInOrder(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		const burst = 280

		peer.fillEvents(burst)

		peer.readEvents(burst)
		peer.end()
	})
}

func TestShouldIgnoreEmptyListAtCapacity(t *testing.T) {
	withTraffic(t, func(peer trafficPeer) {
		peer.fillEvents(queueLimit)

		peer.frame(0x81, emptySessions)
		peer.ping()

		peer.readEvents(queueLimit)
		peer.end()
	})
}

func TestShouldBoundUnreadEvents(t *testing.T) {
	for _, tc := range []struct{ name, record string }{
		{"receive", receiveRecord(strconv.Itoa(queueLimit))},
		{"replaced", replacedEvent},
	} {
		t.Run("should disconnect on "+tc.name+" at capacity", func(t *testing.T) {
			withTraffic(t, func(peer trafficPeer) {
				peer.fillEvents(queueLimit)

				peer.frame(0x81, tc.record)

				requireSuccess(peer.t, openingEOF(peer.wire))
				peer.readEvents(queueLimit)
				if tc.name == "replaced" {
					trafficEvent(peer.t, peer.Connection, relaylink.Replaced)
				}

				const reason = "relay event queue full"
				peer.disconnected(reason)
				wantTrafficError(peer.t, peer.Close(), reason)
			})
		})
	}
}

func TestShouldReportReplacementDuringOpen(t *testing.T) {
	address := handshakePeer(t, "{}\x1e"+replacedEvent+`{"type":7}`, func(peer net.Conn) error {
		_, err := io.Copy(io.Discard, peer)
		return err
	})

	connection, err := relaylink.Open(t.Context(), address, openingToken)

	requireSuccess(t, err)
	trafficEvent(t, connection, relaylink.Replaced)
	wantTrafficError(t, trafficEvent(t, connection, relaylink.Disconnected).Err, "relay disconnected")
	wantTrafficError(t, connection.Close(), "relay disconnected")
}
