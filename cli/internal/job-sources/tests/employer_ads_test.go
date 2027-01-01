package jobsourcestests

import (
	"context"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

func TestShouldCloseOmittedEmployerAds(t *testing.T) {
	t.Parallel()
	const badJob = `{"id":"2","jobUrl":"u","isListed":true}`
	const badItem = "<item><guid>2</guid><link>u</link></item>"
	for _, tc := range []struct {
		name  string
		feed  config.Feed
		body  []byte
		count int
	}{
		{"should close empty boards", ashbyFeed, ashbyJobs(), 0},
		{"should close empty channels", teamtailorFeed, []byte("<rss><channel/></rss>"), 0},
		{"should close malformed jobs", ashbyFeed, ashbyJobs(badJob), 0},
		{"should close malformed items", teamtailorFeed, []byte(strings.Replace(teamtailorRSS, teamtailorItem, badItem, 1)), 0},
		{"should keep repeated jobs", ashbyFeed, ashbyJobs(ashbyJob, ashbyJob, badJob), 2},
		{"should keep repeated items", teamtailorFeed, []byte(strings.Replace(teamtailorRSS, teamtailorItem, teamtailorItem+teamtailorItem+badItem, 1)), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source, input, _ := readEmployer(t, tc.feed, tc.body)

			outcome := jobsources.Read(t.Context(), source, input)

			listings := feedListings(t, outcome, tc.count)
			name := tc.feed.Kind + ":one"
			seen := map[string]bool{}
			listed := []string{}
			if tc.count > 0 {
				seen[name+":1"] = true
				listed = append(listed, name+":1")
			}
			for _, listing := range listings {
				feedAd(t, listing, name, "1", "Cook", "u", "Oslo", "", "")
			}
			batch := outcome.Batch
			if batch.Source != name || batch.SeenIDs == nil || !maps.Equal(batch.SeenIDs, seen) || batch.ListedIDs == nil || *batch.ListedIDs == nil || !slices.Equal(*batch.ListedIDs, listed) {
				t.Errorf("expected complete %s list %v, got %+v", name, listed, batch)
			}
		})
	}
}

func TestShouldAcceptExpandedLatin1(t *testing.T) {
	t.Parallel()
	const limit = 10 << 20
	for _, tc := range []struct {
		name string
		size int
	}{
		{"should allow expansion", limit}, {"should reject excess input", limit + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			padding := strings.Repeat("\xf8", tc.size-len(teamtailorRSS)-len("<x></x>"))
			body := strings.Replace(teamtailorRSS, "</rss>", "<x>"+padding+"</x></rss>", 1)
			source, input, logText := readEmployer(t, teamtailorFeed, []byte(body))

			outcome := jobsources.Read(t.Context(), source, input)

			if tc.size > limit {
				feedRejected(t, outcome, logText(), "teamtailor:one", "too_large")
				return
			}
			listing := feedListings(t, outcome, 1)[0]
			feedAd(t, listing, "teamtailor:one", "1", "Cook", "u", "Oslo", "", "")
		})
	}
}

func TestShouldDiscardFailedFeeds(t *testing.T) {
	t.Parallel()
	relative, private := teamtailorFeed, teamtailorFeed
	relative.Board = "rss"
	private.Board += "?token=private"
	for _, tc := range []struct {
		name     string
		feed     config.Feed
		requests int
		code     string
	}{
		{"should refuse relative URLs", relative, 0, "refused"},
		{"should discard forbidden boards", ashbyFeed, 1, "http_status"},
		{"should discard forbidden channels", private, 1, "http_status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source, input, logText := readEmployer(t, tc.feed, nil)
			requests := 0
			input.Client = webrequests.NewClient(sourceTransport(func(*http.Request) (*http.Response, error) {
				requests++
				return sourcePage(http.StatusForbidden, "secret")
			}))

			outcome := jobsources.Read(t.Context(), source, input)

			lines := logText()
			feedRejected(t, outcome, lines, tc.feed.Kind+":one", tc.code)
			if requests != tc.requests || strings.Contains(lines, "secret") || strings.Contains(lines, "private") || tc.requests == 1 && !strings.Contains(lines, `"status":403`) {
				t.Errorf("got %d requests and log %s", requests, lines)
			}
		})
	}
}

type feedReader func([]byte) (int, error)

func (reader feedReader) Read(buffer []byte) (int, error) { return reader(buffer) }

func TestShouldDiscardCancelledFeeds(t *testing.T) {
	t.Parallel()
	for _, feed := range []config.Feed{ashbyFeed, teamtailorFeed} {
		for _, tc := range []struct {
			name   string
			before bool
		}{
			{"should stop before reading ", true}, {"should stop during reading ", false},
		} {
			t.Run(tc.name+feed.Kind, func(t *testing.T) {
				t.Parallel()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				source, input, _ := readEmployer(t, feed, nil)
				read := false
				input.Client = webrequests.NewClient(sourceTransport(func(*http.Request) (*http.Response, error) {
					body := feedReader(func([]byte) (int, error) { read = true; cancel(); return 0, io.EOF })
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
				}))
				if tc.before {
					cancel()
				}

				outcome := jobsources.Read(ctx, source, input)

				if read == tc.before || !outcome.Cancelled || outcome.Batch != nil || outcome.Err != nil {
					t.Errorf("read=%t, got %+v", read, outcome)
				}
			})
		}
	}
}
