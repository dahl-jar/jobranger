package applylinkstests

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mattn/go-sqlite3"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	applylinks "github.com/dahl-jar/jobranger/cli/internal/apply-links"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/database"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	firstLink  = "https://jobs.example/1"
	secondLink = "https://jobs.example/2"
	storedTime = "2026-10-08T22:30:00+00:00"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (send roundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	return send(request)
}

type page struct {
	code                       int
	location, body, retryAfter string
	failure                    error
}

func scriptedClient(paths *[]string, pages ...page) *webrequests.Client {
	return webrequests.NewClient(roundTrip(func(request *http.Request) (*http.Response, error) {
		*paths = append(*paths, request.URL.Path)
		next := pages[len(*paths)-1]
		if next.failure != nil {
			return nil, next.failure
		}
		header := http.Header{"Location": {next.location}, "Retry-After": {next.retryAfter}}
		return &http.Response{StatusCode: next.code, Header: header, Body: io.NopCloser(strings.NewReader(next.body)), Request: request}, nil
	}))
}

func wantLink(t *testing.T, status string, paths []string, want string, sends int) {
	t.Helper()
	if status != want || len(paths) != sends {
		t.Fatalf("status %q, sends %v; want %q, %d sends", status, paths, want, sends)
	}
}

func TestShouldSkipIneligibleLinks(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"ftp://jobs.example/1", "/x", "https://", "file:///x", "https://FINN.no:443/job-apply", "https://www.finn.no/Job-apply/1", "https://finn.no/job-apply%2F1"} {
		t.Run("should skip "+address, func(t *testing.T) {
			t.Parallel()
			var paths []string
			client := scriptedClient(&paths)

			status := applylinks.Status(t.Context(), client, address)

			wantLink(t, status, paths, "skipped", 0)
		})
	}
}

func TestShouldUseFinalStatus(t *testing.T) {
	t.Parallel()
	for code, want := range map[int]string{404: "expired", 410: "expired", 400: "unknown", 429: "unknown", 500: "unknown", 503: "unknown", 300: "blocked", 302: "blocked", 304: "blocked", 204: "active"} {
		t.Run(fmt.Sprintf("should mark %d %s", code, want), func(t *testing.T) {
			t.Parallel()
			var paths []string
			client := scriptedClient(&paths, page{code: code})

			status := applylinks.Status(t.Context(), client, firstLink)

			wantLink(t, status, paths, want, 1)
		})
	}
}

func TestShouldClassifyLinks(t *testing.T) {
	t.Parallel()
	const stopped = `status:"STOPPED"`
	const bodyLimit = 10 << 20
	const vend = "https://login.vend.no:443/"
	for _, tc := range []struct {
		name, address, want string
		pages               []page
	}{
		{"mark HTTP link active", "http://jobs.example/1", "active", []page{{code: 200}}},
		{"mark padded link active", " " + firstLink + "\n", "active", []page{{code: 200}}},
		{"follow FINN", "https://WWW.FINN.no/job-apply/1", "active", []page{{code: 302, location: firstLink}, {code: 200}}},
		{"skip Vend", firstLink, "skipped", []page{{code: 302, location: vend}, {code: 200}}},
		{"expire gone Vend", firstLink, "expired", []page{{code: 302, location: vend}, {code: 410}}},
		{"skip native FINN", "https://finn.no/job-apply/1", "skipped", []page{{code: 200}}},
		{"mark thehub.io expired", "https://thehub.io/", "expired", []page{{code: 200, body: `<script>status:"EXPIRED"</script>`}}},
		{"mark A.THEHUB.IO:443 expired", "https://A.THEHUB.IO:443/", "expired", []page{{code: 200, body: stopped}}},
		{"mark fakethehub.io active", "https://fakethehub.io/", "active", []page{{code: 200, body: stopped}}},
		{"mark thehub.io.example active", "https://thehub.io.example/", "active", []page{{code: 200, body: stopped}}},
		{"mark thehub.io active", "https://thehub.io/", "active", []page{{code: 200, body: `status: "STOPPED"`}}},
		{"block file redirect", firstLink, "blocked", []page{{code: 302, location: "file:///x"}}},
		{"block refusal", firstLink, "blocked", []page{{failure: fmt.Errorf("send: %w", &webrequests.RefusedError{Reason: "private"})}}},
		{"try invalid port", "https://jobs.example:99999/1", "unknown", []page{{failure: errors.New("invalid port")}}},
		{"mark truncated body unknown", firstLink, "unknown", []page{{failure: io.ErrUnexpectedEOF}}},
		{"limit body", firstLink, "unknown", []page{{code: 200, body: strings.Repeat("\x00", bodyLimit+1)}}},
	} {
		t.Run("should "+tc.name, func(t *testing.T) {
			t.Parallel()
			var paths []string
			client := scriptedClient(&paths, tc.pages...)

			status := applylinks.Status(t.Context(), client, tc.address)

			wantLink(t, status, paths, tc.want, len(tc.pages))
		})
	}
}

type slowBody struct {
	ctx      context.Context
	interval time.Duration
}

func (body slowBody) Read(buffer []byte) (int, error) {
	select {
	case <-body.ctx.Done():
		return 0, body.ctx.Err()
	case <-time.After(body.interval):
		buffer[0] = 'x'
		return 1, nil
	}
}

func TestShouldBoundBodyTime(t *testing.T) {
	t.Parallel()
	for _, interval := range []time.Duration{time.Hour, 10 * time.Second} {
		t.Run("should stop reads spaced "+interval.String(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				client := webrequests.NewClient(roundTrip(func(request *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(slowBody{request.Context(), interval}), Request: request}, nil
				}))
				start := time.Now()

				status := applylinks.Status(t.Context(), client, firstLink)

				if status != "unknown" || time.Since(start) != 30*time.Second {
					t.Fatalf("status %q after %v", status, time.Since(start))
				}
			})
		})
	}
}

func TestShouldShareHostWaits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, delay, address, want string
		elapsed                    time.Duration
		sends                      int
	}{
		{"wait at limit", "10", secondLink, "active", 10 * time.Second, 2},
		{"defer busy host", "120", secondLink, "", 0, 1},
		{"defer busy redirect", "120", "https://other.example/", "", 0, 2},
	} {
		t.Run("should "+tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				var paths []string
				next := page{code: 200}
				if tc.address != secondLink {
					next = page{code: 302, location: secondLink}
				}
				client := scriptedClient(&paths, page{code: 503, retryAfter: tc.delay}, next, page{code: 200})
				if _, err := client.Get(t.Context(), webrequests.Request{URL: firstLink, MaxAttempts: 1}); err != nil {
					t.Fatal(err)
				}
				start := time.Now()

				status := applylinks.Status(t.Context(), client, tc.address)

				if status != tc.want || time.Since(start) != tc.elapsed || len(paths) != tc.sends {
					t.Fatalf("status %q after %v, paths %v", status, time.Since(start), paths)
				}
			})
		})
	}
}

var (
	now     = time.Date(2026, 10, 9, 0, 30, 0, 0, time.FixedZone("Oslo", 7200))
	targets = config.Targets{Subfields: []string{"backend"}}
)

func execute(t *testing.T, records *database.Database, query string, arguments ...any) {
	t.Helper()
	if _, err := records.Exec(t.Context(), query, arguments...); err != nil {
		t.Fatal(err)
	}
}

func pendingStore(t *testing.T, addresses ...string) (*ads.Store, *database.Database) {
	t.Helper()
	records, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "ads.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := records.Close(); err != nil {
			t.Error(err)
		}
	})
	for i, address := range addresses {
		if address == "" {
			address = fmt.Sprintf("https://jobs%d.example/%d", i+1, i+1)
		}
		execute(t, records, `INSERT INTO ads (id,source,source_id,title,company,location,url,dedup_key,first_seen,apply_url,is_programming_job,role_type)
 VALUES (?, 'jobs', ?, 'Go','Acme','Oslo', ?, ?, ?, ?, 1,'backend')`, i+1, i+1, address, i+1, database.FormatTime(now.Add(-time.Duration(i)*time.Hour)), address)
	}
	return ads.NewStore(records, func() time.Time { return now }), records
}

func wantRow(t *testing.T, records *database.Database, id int, status, checked string) {
	t.Helper()
	var closed, reason any
	if status == "expired" {
		closed, reason = storedTime, "filled"
	}
	const query = `SELECT id FROM ads WHERE id=? AND apply_status IS NULLIF(?, '')
 AND apply_checked_at IS NULLIF(?, '') AND closed_at IS ? AND closed_reason IS ?`
	var savedID string
	if err := records.QueryRow(t.Context(), query, id, status, checked, closed, reason).Scan(&savedID); err != nil {
		t.Errorf("row %d: want %q at %q, closure %v %v: %v", id, status, checked, closed, reason, err)
	}
}

func TestShouldSaveEachOutcome(t *testing.T) {
	t.Parallel()
	store, records := pendingStore(t, "", "", "", "", "/x", "")
	var paths []string
	client := scriptedClient(&paths, page{code: 200}, page{code: 404}, page{code: 400}, page{code: 300}, page{code: 200})

	counts, err := applylinks.UpdatePending(t.Context(), client, store, now, targets)

	if err != nil || !maps.Equal(counts, map[string]int{"active": 2, "expired": 1, "unknown": 1, "blocked": 1, "skipped": 1}) {
		t.Fatalf("%v: %v", counts, err)
	}
	for i, status := range []string{"active", "expired", "unknown", "blocked", "skipped", "active"} {
		wantRow(t, records, i+1, status, storedTime)
	}
}

func TestShouldLeaveBusyLinksDue(t *testing.T) {
	t.Parallel()
	store, records := pendingStore(t, firstLink, secondLink, "")
	execute(t, records, "UPDATE ads SET apply_status='active', apply_checked_at='2026-09-30T00:00:00+00:00' WHERE id=2")
	execute(t, records, "UPDATE ads SET apply_checked_at='2026-09-29T00:00:00+00:00' WHERE id=3")
	var paths []string
	client := scriptedClient(&paths, page{code: 503, retryAfter: "120"}, page{code: 200})

	counts, err := applylinks.UpdatePending(t.Context(), client, store, now, targets)

	if err != nil || !maps.Equal(counts, map[string]int{"unknown": 1, "active": 1}) || !slices.Equal(paths, []string{"/1", "/3"}) {
		t.Fatalf("%v %v: %v", paths, counts, err)
	}
	wantRow(t, records, 2, "active", "2026-09-30T00:00:00+00:00")
}

func TestShouldSelectDueLinks(t *testing.T) {
	t.Parallel()
	store, records := pendingStore(t, "", "", "", "", "")
	execute(t, records, "UPDATE ads SET apply_checked_at='2026-10-01T22:29:59+00:00' WHERE id=1")
	execute(t, records, "UPDATE ads SET apply_checked_at='2026-10-01T22:30:00+00:00' WHERE id=2")
	execute(t, records, "UPDATE ads SET deadline='2026-10-08' WHERE id=3")
	execute(t, records, "UPDATE ads SET role_type='mobile' WHERE id=5")
	var paths []string
	client := activeClient(&paths)

	counts, err := applylinks.UpdatePending(t.Context(), client, store, now, targets)

	if err != nil || !maps.Equal(counts, map[string]int{"active": 2}) || !slices.Equal(paths, []string{"/4", "/1"}) {
		t.Fatalf("%v %v: %v", paths, counts, err)
	}
}

func TestShouldLimitPendingLinks(t *testing.T) {
	t.Parallel()
	for scenario, pattern := range map[string]string{"skipped": "/%d", "active": "https://jobs%d.example/", "busy": "https://jobs.example/%d"} {
		addresses := make([]string, 61)
		pages := make([]page, 61)
		for i := range addresses {
			pages[i].code = 200
			addresses[i] = fmt.Sprintf(pattern, i+1)
		}
		var paths []string
		want := map[string]int{scenario: 60}
		if scenario == "busy" {
			addresses[60] = "https://older.example/61"
			pages[0] = page{code: 429, retryAfter: "120"}
			want = map[string]int{"unknown": 1, "active": 1}
		}
		store, records := pendingStore(t, addresses...)

		counts, err := applylinks.UpdatePending(t.Context(), scriptedClient(&paths, pages...), store, now, targets)

		if err != nil || !maps.Equal(counts, want) {
			t.Fatalf("%s: %v, want %v: %v", scenario, counts, want, err)
		}
		if scenario == "busy" {
			wantRow(t, records, 61, "active", storedTime)
		} else {
			wantRow(t, records, 61, "", "")
		}
	}
}

func TestShouldStopBeforeSelection(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	counts, err := applylinks.UpdatePending(ctx, nil, nil, now, targets)

	if counts != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("%v: %v", counts, err)
	}
}

func TestShouldKeepCompletedLinksOnStop(t *testing.T) {
	t.Parallel()
	store, records := pendingStore(t, "", "", "")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var sends int
	client := webrequests.NewClient(roundTrip(func(request *http.Request) (*http.Response, error) {
		sends++
		if request.URL.Path == "/2" {
			cancel()
			return nil, context.Canceled
		}
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: request}, nil
	}))

	counts, err := applylinks.UpdatePending(ctx, client, store, now, targets)

	if counts != nil || !errors.Is(err, context.Canceled) || sends != 2 {
		t.Fatalf("%v after %d sends: %v", counts, sends, err)
	}
	wantRow(t, records, 1, "active", storedTime)
	wantRow(t, records, 2, "", "")
	wantRow(t, records, 3, "", "")
}

func TestShouldStopOnStoreErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, query string
		sends       int
	}{
		{"stop on selection error", "DROP TABLE ads", 0},
		{"stop on write error", `CREATE TRIGGER stop BEFORE UPDATE ON ads WHEN OLD.id='2' BEGIN SELECT RAISE(ABORT,'stop'); END`, 2},
	} {
		t.Run("should "+tc.name, func(t *testing.T) {
			t.Parallel()
			store, records := pendingStore(t, "", "", "")
			execute(t, records, tc.query)
			var paths []string
			client := activeClient(&paths)

			counts, err := applylinks.UpdatePending(t.Context(), client, store, now, targets)

			if _, ok := errors.AsType[sqlite3.Error](err); !ok || counts != nil || len(paths) != tc.sends {
				t.Fatalf("%v %v: %v", paths, counts, err)
			}
			if tc.sends != 0 {
				wantRow(t, records, 1, "active", storedTime)
				wantRow(t, records, 2, "", "")
				wantRow(t, records, 3, "", "")
			}
		})
	}
}

func activeClient(paths *[]string) *webrequests.Client {
	return scriptedClient(paths, page{code: 200}, page{code: 200}, page{code: 200})
}
