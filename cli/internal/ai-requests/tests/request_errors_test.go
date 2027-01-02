package airequeststests

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
)

func expectFailure(t *testing.T, err error, want airequests.Error) {
	t.Helper()
	got, ok := errors.AsType[*airequests.Error](err)
	if !ok || *got != want || err.Error() != want.Message {
		t.Fatalf("error = %#v, want %#v", err, want)
	}
}

func TestShouldClassifyFinalStatuses(t *testing.T) {
	t.Parallel()
	const detail = ": bad field x"
	for _, tc := range []struct {
		status      int
		anthropic   bool
		kind        airequests.Kind
		key, suffix string
	}{
		{400, false, airequests.BadRequest, sampleKey, detail},
		{413, false, airequests.BadRequest, sampleKey, detail},
		{422, false, airequests.BadRequest, sampleKey, detail},
		{401, false, airequests.Auth, sampleKey, ""},
		{403, false, airequests.Auth, sampleKey, ""},
		{404, false, airequests.NotFound, sampleKey, detail},
		{429, false, airequests.RateLimit, sampleKey, detail},
		{529, true, airequests.Overloaded, sampleKey, detail},
		{307, false, airequests.Server, sampleKey, detail},
		{402, false, airequests.Server, sampleKey, detail},
		{408, false, airequests.Server, sampleKey, detail},
		{409, false, airequests.Server, sampleKey, detail},
		{503, false, airequests.Server, sampleKey, detail},
		{529, false, airequests.Server, sampleKey, detail},
		{400, false, airequests.BadRequest, "", ""},
		{400, false, airequests.BadRequest, "field", ""},
	} {
		t.Run(fmt.Sprintf("should classify %d as %s with %q", tc.status, tc.kind, tc.key), func(t *testing.T) {
			t.Parallel()
			reply := airequests.Reply{Status: tc.status, Body: []byte(`{"error":{"message":"bad  field\n x"}}`)}

			err := airequests.StatusError(reply, tc.anthropic, tc.key)

			expectFailure(t, err, airequests.Error{Kind: tc.kind, Status: tc.status, Message: fmt.Sprintf("HTTP %d%s", tc.status, tc.suffix)})
		})
	}
}

func TestShouldCarryOnlySharedDelays(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		values []string
		offset time.Duration
		want   time.Duration
	}{
		{"should keep seconds", []string{"120"}, 0, 120},
		{"should trim spaces", []string{" 45 "}, 0, 45},
		{"should clamp seconds", []string{"301"}, 0, 300},
		{"should saturate overflow", []string{"99999999999999999999"}, 0, 300},
		{"should keep date", nil, 30 * time.Second, 30},
		{"should ignore past", nil, -time.Minute, 0},
		{"should clamp date", nil, time.Hour, 300},
		{"should take first", []string{"7", "9"}, 0, 7},
		{"should ignore absent", nil, 0, 0},
		{"should ignore blank", []string{" "}, 0, 0},
		{"should ignore words", []string{"soon"}, 0, 0},
		{"should ignore negative", []string{"-5"}, 0, 0},
		{"should ignore fraction", []string{"1.5"}, 0, 0},
		{"should ignore non ASCII", []string{"١٢"}, 0, 0},
		{"should ignore milliseconds", []string{}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				header := http.Header{"Retry-After": tc.values}
				if tc.offset != 0 {
					header.Set("Retry-After", time.Now().Add(tc.offset).UTC().Format(http.TimeFormat))
				}
				if tc.values != nil && len(tc.values) == 0 {
					header.Set("Retry-After-Ms", "2000")
				}
				for status, kind := range map[int]airequests.Kind{429: airequests.RateLimit, 529: airequests.Overloaded} {
					reply := airequests.Reply{Status: status, Header: header}

					err := airequests.StatusError(reply, status == 529, "")

					expectFailure(t, err, airequests.Error{Status: status, Kind: kind, Message: fmt.Sprintf("HTTP %d", status), RetryAfter: tc.want * time.Second})
				}
			})
		})
	}

	const standardStatus = false
	reply := airequests.Reply{Status: 503, Header: http.Header{"Retry-After": {"7"}}}

	err := airequests.StatusError(reply, standardStatus, "")

	expectFailure(t, err, airequests.Error{Status: 503, Kind: airequests.Server, Message: "HTTP 503"})
}

func TestShouldNameUnreadableService(t *testing.T) {
	t.Parallel()

	err := airequests.UnreadableError("OpenRouter")

	expectFailure(t, err, airequests.Error{Kind: airequests.Server, Message: "OpenRouter sent a reply jobranger could not read"})
}
