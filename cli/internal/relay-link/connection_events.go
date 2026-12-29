package relaylink

import (
	"encoding/base64"
	"encoding/json"

	relaysession "github.com/dahl-jar/jobranger/cli/internal/relay-session"
)

type EventKind uint8

const (
	Received EventKind = iota + 1
	SessionsClosed
	Replaced
	Disconnected
)

type Event struct {
	Kind       EventKind
	Envelope   []byte
	SessionIDs []string
	Err        error
}

const eventCapacity = 512

func (connection *Connection) drain() bool {
	taken := false
	for connection.usable(false) {
		event := connection.session.NextEvent()
		switch event.Kind {
		case relaysession.None:
			return taken
		case relaysession.Ready:
			close(connection.ready)
		case relaysession.Received:
			connection.publish(Event{Kind: Received, Envelope: event.Text})
		case relaysession.SessionsClosed:
			connection.publish(Event{Kind: SessionsClosed, SessionIDs: sessionIDs(event.Text)})
		case relaysession.Replaced:
			connection.publish(Event{Kind: Replaced})
		case relaysession.SendDone:
			connection.complete(event.SendID, nil)
		case relaysession.SendFailed:
			connection.complete(event.SendID, sendFailure(event.Text))
		case relaysession.Ended:
			connection.finish(endCause(event))
		}
		taken = true
	}
	return taken
}

func endCause(event relaysession.Event) error {
	switch event.Reason {
	case relaysession.Caller:
		return nil
	case relaysession.HandshakeRefused:
		return unavailable("relay handshake failed")
	case relaysession.BrokenHub, relaysession.BrokenSocket:
		return unavailable(string(event.Text))
	case relaysession.MessageTooLarge:
		return unavailable(ErrMessageTooLarge.Error())
	case relaysession.Silence:
		return unavailable("relay silent")
	case relaysession.Closed:
		return unavailable(disconnectedReason)
	}
	return unavailable(disconnectedReason)
}

func (connection *Connection) publish(event Event) {
	if event.Kind == SessionsClosed && len(event.SessionIDs) == 0 {
		return
	}
	if len(connection.events) < eventCapacity {
		connection.events <- event
		return
	}
	if event.Kind == Replaced {
		connection.events <- event
	}
	connection.stop(unavailable("relay event queue full"))
}

func sessionIDs(argument []byte) []string {
	const idBytes = 16
	var fields map[string]json.RawMessage
	var entries []json.RawMessage
	if json.Unmarshal(argument, &fields) != nil || json.Unmarshal(fields["sids"], &entries) != nil {
		return nil
	}
	encoding := base64.RawURLEncoding.Strict()
	var ids []string
	for _, entry := range entries {
		var id string
		if json.Unmarshal(entry, &id) != nil {
			continue
		}
		decoded, err := encoding.DecodeString(id)
		if err == nil && len(decoded) == idBytes && encoding.EncodeToString(decoded) == id {
			ids = append(ids, id)
		}
	}
	return ids
}
