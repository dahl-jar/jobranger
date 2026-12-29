package relaylink

import (
	"context"
	"time"
	"unicode/utf8"

	relaysession "github.com/dahl-jar/jobranger/cli/internal/relay-session"
)

const sendLimit = 30 * time.Second

type waiter struct {
	id     uint64
	result chan error
}

func (connection *Connection) Send(ctx context.Context, envelope []byte) error {
	attempt, cancel := context.WithTimeout(ctx, sendLimit)
	defer cancel()
	for {
		pending, admission, err := connection.admit(ctx, attempt, envelope)
		if err != nil {
			return err
		}
		if pending != nil {
			return connection.waitForReply(ctx, attempt, pending.id, pending.result)
		}
		select {
		case <-admission:
		case <-attempt.Done():
		case <-connection.ended:
		}
	}
}

func (connection *Connection) admit(ctx, attempt context.Context, envelope []byte) (*waiter, <-chan struct{}, error) {
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	if !connection.usable(true) {
		return nil, nil, connection.sendEnd()
	}
	if err := sendExpiry(ctx, attempt); err != nil {
		return nil, nil, err
	}
	if len(envelope) > relaysession.MessageBytes {
		return nil, nil, ErrMessageTooLarge
	}
	if !utf8.Valid(envelope) {
		return nil, nil, ErrInvalidText
	}
	if connection.waiter != nil {
		return nil, connection.admission, nil
	}
	return connection.queue(envelope)
}

func sendExpiry(ctx, attempt context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if attempt.Err() != nil {
		return unavailable("relay send timed out")
	}
	return nil
}

func (connection *Connection) sendEnd() error {
	if connection.cause != nil {
		return unavailable(connection.cause.Error())
	}
	return unavailable(disconnectedReason)
}

func (connection *Connection) queue(envelope []byte) (*waiter, <-chan struct{}, error) {
	id, status := connection.session.Send(envelope)
	var pending *waiter
	if status == relaysession.Queued {
		pending = &waiter{id: id, result: make(chan error, 1)}
		connection.waiter = pending
	}
	connection.drain()
	wake(connection.wakeWriter)
	wake(connection.wakeSupervisor)
	switch status {
	case relaysession.Queued:
		return pending, nil, nil
	case relaysession.TooLarge:
		return nil, nil, ErrMessageTooLarge
	case relaysession.Busy:
		connection.stop(unavailable(disconnectedReason))
	case relaysession.SendEnded:
	}
	return nil, nil, connection.sendEnd()
}

func (connection *Connection) complete(id uint64, failure error) {
	if connection.waiter == nil || connection.waiter.id != id {
		return
	}
	connection.waiter.result <- failure
	connection.waiter = nil
	close(connection.admission)
	connection.admission = make(chan struct{})
}

func (connection *Connection) waitForReply(ctx, attempt context.Context, id uint64, result <-chan error) error {
	select {
	case err := <-result:
		return err
	case <-attempt.Done():
	case <-connection.ended:
	}
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	select {
	case err := <-result:
		return err
	default:
	}
	if connection.waiter == nil || connection.waiter.id != id {
		return connection.sendEnd()
	}
	if connection.usable(true) {
		connection.session.Cancel(id)
	}
	err := sendExpiry(ctx, attempt)
	connection.complete(id, err)
	return err
}
