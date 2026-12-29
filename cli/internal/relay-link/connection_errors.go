package relaylink

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

const disconnectedReason = "relay disconnected"

type UnavailableError struct {
	RetryAfter time.Duration
	Reason     string
}

func (failure *UnavailableError) Error() string { return failure.Reason }

type RefusedError struct{ Code string }

func (failure *RefusedError) Error() string { return "relay refused send" }

var (
	ErrMessageTooLarge = errors.New("relay message exceeds 65536 bytes")
	ErrInvalidText     = errors.New("relay message is not valid UTF-8")
)

var refusalCode = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

func sendFailure(text []byte) error {
	const marker = "HubException: "
	var message string
	if json.Unmarshal(text, &message) == nil {
		if start := strings.LastIndex(message, marker); start >= 0 {
			code := message[start+len(marker):]
			if refusalCode.MatchString(code) {
				return &RefusedError{Code: strings.Clone(code)}
			}
		}
	}
	return unavailable("relay send failed")
}

func unavailable(reason string) error { return &UnavailableError{Reason: reason} }
