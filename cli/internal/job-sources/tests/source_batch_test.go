package jobsourcestests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

type trialSource func() (jobsources.Batch, error)

func (source trialSource) Name() string { return "nav" }

func (source trialSource) Fetch(context.Context, jobsources.Input) (jobsources.Batch, error) {
	return source()
}

func TestShouldKeepReturnedBatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		batch jobsources.Batch
	}{
		{"should leave inventory absent", jobsources.Batch{Source: "nav"}},
		{"should keep empty inventory on a stop", jobsources.Batch{Source: "nav", Partial: true, ListedIDs: &[]string{}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source := trialSource(func() (jobsources.Batch, error) { return tc.batch, nil })

			outcome := jobsources.Read(t.Context(), source, jobsources.Input{})

			if outcome.Err != nil || outcome.Source != "nav" || outcome.Cancelled != tc.batch.Partial || outcome.Batch == nil || outcome.Batch.ListedIDs != tc.batch.ListedIDs || outcome.Batch.Source != "nav" || outcome.Batch.Partial != tc.batch.Partial {
				t.Errorf("read = %+v, want batch %+v", outcome, tc.batch)
			}
		})
	}
}

func TestShouldKeepFailedProgress(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	input, path := sourceInput(t, nil)
	batch := &jobsources.Batch{SeenIDs: map[string]bool{"nav:1": true}}
	failure := &jobsources.FailedError{Reason: "nav feed failed", Batch: batch, Cause: context.Canceled}
	wrapped := fmt.Errorf("fetch: %w", failure)
	source := trialSource(func() (jobsources.Batch, error) { return jobsources.Batch{}, wrapped })

	outcome := jobsources.Read(ctx, source, input)

	if outcome.Source != "nav" || outcome.Cancelled || outcome.Batch != batch || !errors.Is(outcome.Err, wrapped) || !errors.Is(outcome.Err, context.Canceled) || failure.Error() != "nav feed failed" {
		t.Errorf("read = %+v, want wrapped failure with progress", outcome)
	}
	wantSourceEvent(t, path, "nav", "source.failed", "request_failed", 0, "")
}

func TestShouldRespectCallerCancellation(t *testing.T) {
	t.Parallel()
	t.Run("should stop silently when cancelled", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		input, path := sourceInput(t, nil)
		source := trialSource(func() (jobsources.Batch, error) { return jobsources.Batch{}, fmt.Errorf("fetch: %w", context.Canceled) })

		outcome := jobsources.Read(ctx, source, input)

		if outcome != (jobsources.Outcome{Source: "nav", Cancelled: true}) {
			t.Errorf("read = %+v, want cancellation only", outcome)
		}
		wantSourceEvent(t, path, "nav", "", "", 0, "")
	})
	t.Run("should report timeout with live parent", func(t *testing.T) {
		t.Parallel()
		input, path := sourceInput(t, nil)
		source := trialSource(func() (jobsources.Batch, error) { return jobsources.Batch{}, context.DeadlineExceeded })

		outcome := jobsources.Read(t.Context(), source, input)

		if outcome.Source != "nav" || outcome.Cancelled || outcome.Batch != nil || !errors.Is(outcome.Err, context.DeadlineExceeded) {
			t.Errorf("read = %+v, want timeout only", outcome)
		}
		wantSourceEvent(t, path, "nav", "source.failed", "timeout", 0, "")
	})
}

func TestShouldContainPanic(t *testing.T) {
	t.Parallel()
	input, path := sourceInput(t, nil)
	source := trialSource(func() (jobsources.Batch, error) { panic("token=private") })

	outcome := jobsources.Read(t.Context(), source, input)

	failure, ok := errors.AsType[*jobsources.FailedError](outcome.Err)
	if !ok || failure.Reason != "source crashed" || failure.Cause != nil || failure.Batch != nil || outcome.Source != "nav" || outcome.Cancelled || outcome.Batch != nil {
		t.Errorf("read = %+v, want crash only", outcome)
	}
	wantSourceEvent(t, path, "nav", "source.crashed", "panic", 0, "")
}

func TestShouldExplainFailures(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		cause  error
		code   string
		status int
	}{
		{"should report HTTP status", fmt.Errorf("fetch: %w", &webrequests.StatusError{Status: 503}), "http_status", 503},
		{"should hide refusal details", &webrequests.RefusedError{Reason: "?token=x"}, "refused", 0},
		{"should report oversized body", webrequests.ErrBodyTooLarge, "too_large", 0},
		{"should report request deadline", context.DeadlineExceeded, "timeout", 0},
		{"should report transport deadline", os.ErrDeadlineExceeded, "timeout", 0},
		{"should report interrupted body", io.ErrUnexpectedEOF, "incomplete", 0},
		{"should report missing result", nil, "missing_result", 0},
		{"should hide unknown error", errors.New("private text"), "request_failed", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input, path := sourceInput(t, nil)
			failure := &jobsources.FailedError{Reason: "private reason", Cause: tc.cause}
			source := trialSource(func() (jobsources.Batch, error) { return jobsources.Batch{}, failure })

			outcome := jobsources.Read(t.Context(), source, input)

			if !errors.Is(outcome.Err, failure) {
				t.Errorf("error = %v, want %v", outcome.Err, failure)
			}
			wantSourceEvent(t, path, "nav", "source.failed", tc.code, tc.status, "")
		})
	}
	t.Run("should explain malformed Ashby JSON", func(t *testing.T) {
		t.Parallel()
		input, path := sourceInput(t, func(*http.Request) (*http.Response, error) { return sourcePage(http.StatusOK, string(ashbyJobs("{"))) })
		source := jobsources.Enabled(config.Sources{Employers: true, EmployerFeeds: []config.Feed{ashbyFeed}})[0]

		outcome := jobsources.Read(t.Context(), source, input)

		if outcome.Err == nil || outcome.Batch != nil {
			t.Errorf("read = %+v, want failure", outcome)
		}
		wantSourceEvent(t, path, "ashby:one", "source.failed", "invalid_response", 0, "ashby returned malformed JSON")
	})
}

func TestShouldLogUnavailableSources(t *testing.T) {
	t.Parallel()
	feeds := []config.Feed{{Kind: "ashby", Key: "one", Board: "hidden-board"}, {Kind: "teamtailor", Key: "two", Board: "https://jobs.test/?token=hidden-token"}}
	sources := jobsources.Enabled(config.Sources{Finn: true, Nav: true, LinkedIn: true, Employers: true, EmployerFeeds: feeds})
	for _, source := range sources {
		t.Run("should report "+source.Name(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				input, path := sourceInput(t, func(*http.Request) (*http.Response, error) {
					return sourcePage(http.StatusServiceUnavailable, "hidden-body")
				})
				input.Plan.LinkedInKeywords = []string{"hidden-query"}
				input.Plan.FinnOccupations = []string{"hidden-category"}

				outcome := jobsources.Read(t.Context(), source, input)

				body, err := os.ReadFile(path)
				if err != nil || outcome.Err == nil || strings.Contains(string(body), "hidden-") {
					t.Fatalf("failure %v, log %s, read %v", outcome.Err, body, err)
				}
				lines := strings.Split(strings.TrimSpace(string(body)), "\n")
				var event map[string]any
				if err := json.Unmarshal([]byte(lines[len(lines)-1]), &event); err != nil {
					t.Fatal(err)
				}
				if event["event"] != "source.failed" || event["source"] != source.Name() || event["status"] != float64(503) || event["failure"] != "http_status" {
					t.Fatal(event)
				}
			})
		})
	}
}
