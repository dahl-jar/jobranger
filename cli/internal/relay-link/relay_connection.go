package relaylink

import (
	"context"
	"sync"
	"time"

	relaysession "github.com/dahl-jar/jobranger/cli/internal/relay-session"
)

const (
	openLimit  = 15 * time.Second
	closeLimit = time.Second
)

type Connection struct {
	socket         *socket
	session        *relaysession.Session
	mutex          sync.Mutex
	closing        bool
	cause          error
	deadline       time.Time
	waiter         *waiter
	admission      chan struct{}
	events         chan Event
	workers        sync.WaitGroup
	supervisor     sync.WaitGroup
	ready          chan struct{}
	wakeWriter     chan struct{}
	wakeSupervisor chan struct{}
	ended          chan struct{}
	stopped        chan struct{}
	joined         chan struct{}
}

func Open(ctx context.Context, relayURL string, token string) (*Connection, error) {
	attempt, cancel := context.WithTimeout(ctx, openLimit)
	defer cancel()
	stream, err := upgrade(attempt, relayURL, token)
	if err != nil {
		return nil, openingCause(ctx, attempt, err)
	}
	session, err := relaysession.New()
	if err != nil {
		stream.discard()
		return nil, openingCause(ctx, attempt, &UnavailableError{Reason: "relay handshake failed"})
	}
	connection := &Connection{
		socket: stream, session: session, admission: make(chan struct{}),
		events: make(chan Event, eventCapacity+2), ready: make(chan struct{}),
		wakeWriter: make(chan struct{}, 1), wakeSupervisor: make(chan struct{}, 1),
		ended: make(chan struct{}), stopped: make(chan struct{}), joined: make(chan struct{}),
	}
	connection.workers.Go(connection.readMessages)
	connection.workers.Go(connection.writeMessages)
	connection.supervisor.Go(func() { connection.supervise(ctx) })
	return connection.awaitReady(ctx, attempt)
}

func openingCause(ctx, attempt context.Context, failure error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if attempt.Err() != nil {
		return &UnavailableError{Reason: "relay open timed out"}
	}
	return failure
}

func (connection *Connection) awaitReady(ctx, attempt context.Context) (*Connection, error) {
	select {
	case <-connection.ready:
	case <-connection.ended:
	case <-attempt.Done():
	}
	connection.mutex.Lock()
	cause := openingCause(ctx, attempt, nil)
	if cause == nil && connection.accepted() {
		connection.mutex.Unlock()
		return connection, nil
	}
	if connection.usable(false) {
		connection.stop(cause)
	}
	connection.mutex.Unlock()
	return nil, connection.join()
}

func (connection *Connection) accepted() bool {
	select {
	case <-connection.ready:
		return true
	default:
		return false
	}
}

func (connection *Connection) Events() <-chan Event { return connection.events }

func (connection *Connection) Close() error {
	entry := time.Now()
	connection.mutex.Lock()
	if connection.usable(true) {
		connection.session.Expire()
		connection.drain()
	}
	if connection.usable(true) {
		connection.closing = true
		connection.deadline = entry.Add(closeLimit)
		connection.session.Close()
		wake(connection.wakeWriter)
		wake(connection.wakeSupervisor)
	}
	connection.mutex.Unlock()
	return connection.join()
}

func (connection *Connection) join() error {
	<-connection.joined
	connection.supervisor.Wait()
	return connection.cause
}

func (connection *Connection) supervise(ctx context.Context) {
	for {
		select {
		case <-connection.stopped:
			connection.socket.discard()
			connection.workers.Wait()
			connection.mutex.Lock()
			connection.session.Free()
			connection.session = nil
			connection.mutex.Unlock()
			close(connection.joined)
			return
		case <-connection.nextWake():
			connection.checkTime()
		case <-connection.wakeSupervisor:
		case <-ctx.Done():
			connection.mutex.Lock()
			cause := ctx.Err()
			if connection.closing {
				cause = nil
			}
			connection.stop(cause)
			connection.mutex.Unlock()
			ctx = context.WithoutCancel(ctx)
		}
	}
}

func (connection *Connection) nextWake() <-chan time.Time {
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	deadline := connection.deadline
	if connection.usable(false) {
		if delay, enabled := connection.session.NextDelay(); enabled {
			next := time.Now().Add(delay)
			if deadline.IsZero() || next.Before(deadline) {
				deadline = next
			}
		}
	}
	if deadline.IsZero() {
		return nil
	}
	return time.After(time.Until(deadline))
}

func (connection *Connection) checkTime() {
	connection.mutex.Lock()
	defer connection.mutex.Unlock()
	if !connection.deadline.IsZero() && !time.Now().Before(connection.deadline) {
		connection.stop(nil)
		return
	}
	if connection.usable(false) {
		connection.session.Expire()
		connection.drain()
		wake(connection.wakeWriter)
	}
}

func (connection *Connection) usable(forSend bool) bool {
	select {
	case <-connection.ended:
		return false
	case <-connection.stopped:
		return false
	default:
		return connection.session != nil && (!forSend || !connection.closing)
	}
}

func (connection *Connection) stop(cause error) {
	select {
	case <-connection.stopped:
		return
	default:
	}
	if connection.usable(false) {
		connection.finish(cause)
	}
	close(connection.stopped)
}

func wake(signal chan<- struct{}) {
	select {
	case signal <- struct{}{}:
	default:
	}
}
