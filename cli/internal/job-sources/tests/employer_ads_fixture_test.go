package jobsourcestests

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

func readEmployer(t *testing.T, feed config.Feed, body []byte) (jobsources.Source, jobsources.Input, func() string) {
	t.Helper()
	directory := t.TempDir()
	now := time.Date(2026, time.August, 24, 12, 0, 0, 0, time.UTC)
	source := jobsources.Enabled(config.Sources{Employers: true, EmployerFeeds: []config.Feed{feed}})[0]
	client := webrequests.NewClient(sourceTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
	}))
	input := jobsources.Input{Client: client, Log: logs.New(directory, func() time.Time { return now }), RunStarted: now}
	return source, input, func() string {
		contents, err := os.ReadFile(filepath.Join(directory, "2026-08-24.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		return string(contents)
	}
}

func feedListings(t *testing.T, outcome jobsources.Outcome, count int) []ads.Ad {
	t.Helper()
	if outcome.Err != nil || outcome.Cancelled || outcome.Batch == nil || outcome.Batch.Partial || len(outcome.Batch.Ads) != count {
		t.Fatalf("expected %d complete listings, got %+v, batch %+v", count, outcome, outcome.Batch)
	}
	return outcome.Batch.Ads
}

func feedRejected(t *testing.T, outcome jobsources.Outcome, logText, source, code string) {
	t.Helper()
	if outcome.Err == nil || outcome.Cancelled || outcome.Batch != nil || !strings.Contains(logText, source) || !strings.Contains(logText, code) {
		t.Errorf("expected %s failure for %s, got %+v and log %s", code, source, outcome, logText)
	}
}

func feedAd(t *testing.T, listing ads.Ad, source, identifier, title, address, location, description, published string) {
	t.Helper()
	wantText(t, "listing.Description", listing.Description, description)
	if listing.ID != source+":"+identifier || listing.Source != source || listing.SourceID != identifier || listing.Company != "Acme" ||
		listing.Title != title || listing.URL != address || listing.Location != location || listing.ApplyURL != nil {
		t.Errorf("unexpected listing for %s:%s: %+v", source, identifier, listing)
	}
	checkFeedPublication(t, listing, published)
}

func checkFeedPublication(t *testing.T, listing ads.Ad, published string) {
	t.Helper()
	if (published == "") != (listing.Published == nil) || listing.Published != nil && *listing.Published != published {
		t.Errorf("expected publication %q for %s, got %v", published, listing.ID, listing.Published)
	}
}
