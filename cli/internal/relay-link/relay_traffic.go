package relaylink

import (
	"time"

	relaysession "github.com/dahl-jar/jobranger/cli/internal/relay-session"
)

const readSize = 16384

func (connection *Connection) readMessages() {
	input := make([]byte, readSize)
	for {
		size, err := connection.socket.body.Read(input)
		for tail := input[:size]; len(tail) > 0; {
			tail = tail[connection.consume(tail):]
			select {
			case <-connection.ended:
				return
			default:
			}
		}
		select {
		case <-connection.ended:
			return
		default:
		}
		if err != nil {
			connection.readFailure()
			return
		}
	}
}

func (connection *Connection) readFailure() {
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	if connection.usable(false) {
		connection.stop(connection.socketFailure())
	}
}

func (connection *Connection) socketFailure() error {
	if connection.closing {
		return nil
	}
	return unavailable(disconnectedReason)
}

func (connection *Connection) consume(input []byte) int {
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	if !connection.usable(false) {
		return 0
	}
	consumed := connection.session.Read(input)
	taken := connection.drain()
	if consumed == 0 && !taken {
		connection.stop(unavailable(disconnectedReason))
	}
	wake(connection.wakeWriter)
	wake(connection.wakeSupervisor)
	return consumed
}

func (connection *Connection) writeMessages() {
	output := make([]byte, relaysession.FrameBytes)
	for {
		size := connection.nextFrame(output)
		if size == 0 {
			select {
			case <-connection.stopped:
				return
			case <-connection.wakeWriter:
				continue
			}
		}
		written, err := connection.socket.body.Write(output[:size])
		if err != nil || written != size {
			connection.mutex.Lock()
			connection.stop(connection.socketFailure())
			connection.mutex.Unlock()
			return
		}
	}
}

func (connection *Connection) nextFrame(output []byte) int {
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	select {
	case <-connection.stopped:
		return 0
	default:
	}
	size := connection.session.Write(output)
	connection.drain()
	wake(connection.wakeSupervisor)
	if size == 0 && !connection.usable(false) {
		connection.stop(connection.cause)
	}
	return size
}

func (connection *Connection) finish(cause error) {
	select {
	case <-connection.ended:
		return
	default:
	}
	connection.cause = cause
	if connection.waiter != nil {
		connection.complete(connection.waiter.id, connection.sendEnd())
	}
	deadline := time.Now().Add(closeLimit)
	if connection.deadline.IsZero() || deadline.Before(connection.deadline) {
		connection.deadline = deadline
	}
	connection.events <- Event{Kind: Disconnected, Err: cause}
	close(connection.events)
	close(connection.ended)
	wake(connection.wakeWriter)
	wake(connection.wakeSupervisor)
}
