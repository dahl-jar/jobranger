package webrequests

import (
	"context"
	"errors"
	"fmt"
	"os"
)

type StatusError struct {
	Status int
	Host   string
}

func (failure *StatusError) Error() string {
	return fmt.Sprintf("source answered status=%d host=%s", failure.Status, failure.Host)
}

type RefusedError struct {
	Reason string
}

func (failure *RefusedError) Error() string {
	return "request refused reason=" + failure.Reason
}

var (
	ErrBodyTooLarge = errors.New("response body too large")
	ErrHostBusy     = errors.New("host busy")
)

func (client *Client) failure(ctx context.Context, original, host string, err error) (bool, error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}

	if refusal, ok := errors.AsType[*RefusedError](err); ok {
		return false, refusal
	}

	if errors.Is(err, ErrBodyTooLarge) {
		return false, ErrBodyTooLarge
	}

	retry := !errors.Is(err, ErrHostBusy)
	if retry {
		client.limits.delay(host, failureDelay)
	}

	return retry, fmt.Errorf("web request failed host=%s: %w", original, err)
}

func hopFailure(ctx context.Context, err error) error {
	if err == nil || ctx.Err() == nil || errors.Is(err, ErrBodyTooLarge) {
		return err
	}

	if refusal, ok := errors.AsType[*RefusedError](err); ok {
		return refusal
	}

	return os.ErrDeadlineExceeded
}
