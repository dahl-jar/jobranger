package jobsources

import (
	"context"
	"errors"
	"io"
	"net"

	"github.com/dahl-jar/jobranger/cli/internal/logs"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

type FailedError struct {
	Reason string
	Batch  *Batch
	Cause  error
}

func (failure *FailedError) Error() string {
	return failure.Reason
}

func (failure *FailedError) Unwrap() error {
	return failure.Cause
}

type invalidResponse string

func (reason invalidResponse) Error() string {
	return string(reason)
}

func sourceFailure(err error) logs.SourceFailure {
	if failure, ok := errors.AsType[*FailedError](err); ok {
		err = failure.Cause
	}
	if status, ok := errors.AsType[*webrequests.StatusError](err); ok {
		return logs.SourceFailure{Code: logs.HTTPStatus, Status: status.Status}
	}
	if _, ok := errors.AsType[*webrequests.RefusedError](err); ok {
		return logs.SourceFailure{Code: logs.RequestRefused}
	}
	if errors.Is(err, webrequests.ErrBodyTooLarge) {
		return logs.SourceFailure{Code: logs.BodyTooLarge}
	}
	return responseFailure(err)
}

func responseFailure(err error) logs.SourceFailure {
	network, ok := errors.AsType[net.Error](err)
	if errors.Is(err, context.DeadlineExceeded) || (ok && network.Timeout()) {
		return logs.SourceFailure{Code: logs.RequestTimeout}
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return logs.SourceFailure{Code: logs.IncompleteBody}
	}
	if reason, ok := errors.AsType[invalidResponse](err); ok {
		return logs.SourceFailure{Code: logs.InvalidResponse, Reason: string(reason)}
	}
	if err == nil {
		return logs.SourceFailure{Code: logs.MissingResult}
	}
	return logs.SourceFailure{Code: logs.RequestFailed}
}
