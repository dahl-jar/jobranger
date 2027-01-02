package airequests

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Kind int

const (
	BadRequest Kind = iota + 1
	Auth
	NotFound
	RateLimit
	Overloaded
	Server
	Connection
)

type Reply struct {
	Status int
	Header http.Header
	Body   []byte
}

type Error struct {
	Kind       Kind
	Status     int
	Message    string
	RetryAfter time.Duration
}

const (
	overloadedStatus = 529
	retryHeader      = "Retry-After"
	sharedLimit      = 300 * time.Second
)

var kindNames = [...]string{
	BadRequest: "BadRequest", Auth: "Auth", NotFound: "NotFound", RateLimit: "RateLimit", Overloaded: "Overloaded", Server: "Server", Connection: "Connection",
}

func (kind Kind) String() string {
	if kind < BadRequest || int(kind) >= len(kindNames) {
		return "Unknown"
	}
	return kindNames[kind]
}

func (failure *Error) Error() string { return failure.Message }

func statusKind(status int, anthropic bool) Kind {
	switch status {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return BadRequest
	case http.StatusUnauthorized, http.StatusForbidden:
		return Auth
	case http.StatusNotFound:
		return NotFound
	case http.StatusTooManyRequests:
		return RateLimit
	case overloadedStatus:
		if anthropic {
			return Overloaded
		}
	}
	return Server
}

func StatusError(reply Reply, anthropic bool, key string) *Error {
	kind := statusKind(reply.Status, anthropic)
	failure := &Error{Kind: kind, Status: reply.Status, Message: fmt.Sprintf("HTTP %d", reply.Status)}
	if kind != Auth {
		if detail := Detail(reply.Body, key); detail != "" {
			failure.Message += ": " + detail
		}
	}
	if kind == RateLimit || kind == Overloaded {
		failure.RetryAfter = sharedDelay(reply.Header.Get(retryHeader), time.Now())
	}
	return failure
}

func UnreadableError(service string) *Error {
	return &Error{Kind: Server, Message: service + " sent a reply jobranger could not read"}
}

func sharedDelay(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if strings.IndexFunc(value, func(character rune) bool { return character < '0' || character > '9' }) < 0 {
		seconds, err := strconv.ParseUint(value, 10, 64)
		if err != nil || seconds > uint64(sharedLimit/time.Second) {
			return sharedLimit
		}
		return time.Duration(seconds) * time.Second
	}
	date, err := http.ParseTime(value)
	if err != nil {
		return 0
	}
	return min(sharedLimit, max(0, date.Sub(now)))
}
