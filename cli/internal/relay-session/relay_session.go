package relaysession

/*
#cgo CFLAGS: -std=c17 -Wall -Wextra
#include "relay_session.h"
*/
import "C"

import (
	"crypto/rand"
	"errors"
	"math"
	"time"
	"unsafe"
)

const (
	MessageBytes = C.RELAY_MESSAGE_BYTES
	FrameBytes   = C.RELAY_FRAME_BYTES
)

type Session struct {
	handle *C.struct_relay_session
	epoch  time.Time
}

type SendResult uint8

const (
	Queued SendResult = iota
	TooLarge
	Busy
	SendEnded
)

type EventKind uint8

const (
	None EventKind = iota
	Ready
	Received
	SessionsClosed
	Replaced
	SendDone
	SendFailed
	Ended
)

type EndReason uint8

const (
	Closed EndReason = iota
	MessageTooLarge
	BrokenSocket
	BrokenHub
	HandshakeRefused
	Silence
	Caller
)

type Event struct {
	Kind   EventKind
	SendID uint64
	Text   []byte
	Reason EndReason
}

func New() (*Session, error) {
	epoch := time.Now()
	handle := C.relay_session_new()
	if handle == nil {
		return nil, errors.New("relay session allocation failed")
	}
	return &Session{handle: handle, epoch: epoch}, nil
}

func (session *Session) elapsed() int64 { return time.Since(session.epoch).Milliseconds() }

func borrowedBytes(buffer []byte) *C.uint8_t {
	if len(buffer) == 0 {
		return nil
	}
	return (*C.uint8_t)(&buffer[0])
}

func (session *Session) Read(input []byte) int {
	return int(C.relay_session_read(session.handle, borrowedBytes(input), C.size_t(len(input)), C.int64_t(session.elapsed())))
}

func (session *Session) Send(envelope []byte) (uint64, SendResult) {
	var id C.uint64_t
	result := C.relay_session_send(session.handle, borrowedBytes(envelope), C.size_t(len(envelope)), C.int64_t(session.elapsed()), &id)
	return uint64(id), SendResult(result)
}

func (session *Session) Cancel(id uint64) { C.relay_session_cancel(session.handle, C.uint64_t(id)) }

func (session *Session) Write(output []byte) int {
	var mask [4]byte
	rand.Read(mask[:])
	return int(C.relay_session_write(session.handle, borrowedBytes(output), C.size_t(len(output)), borrowedBytes(mask[:]), C.int64_t(session.elapsed())))
}

func (session *Session) NextEvent() Event {
	next := C.relay_session_next_event(session.handle)
	event := Event{Kind: EventKind(next.kind), SendID: uint64(next.send_id), Reason: EndReason(next.reason)}
	text := next.text
	if text.length != 0 {
		event.Text = C.GoBytes(unsafe.Pointer(text.bytes), C.int(text.length))
	}
	return event
}

func (session *Session) NextDelay() (time.Duration, bool) {
	next := C.relay_session_next_time(session.handle)
	if next == math.MaxInt64 {
		return 0, false
	}
	delay := max(int64(next)-session.elapsed(), 0)
	return time.Duration(delay) * time.Millisecond, true
}

func (session *Session) Expire() {
	C.relay_session_check_time(session.handle, C.int64_t(session.elapsed()))
}

func (session *Session) Close() { C.relay_session_close(session.handle) }

func (session *Session) Free() {
	C.relay_session_free(session.handle)
	session.handle = nil
}
