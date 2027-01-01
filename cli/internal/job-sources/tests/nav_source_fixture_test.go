package jobsourcestests

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	navHost      = "https://pam-stilling-feed.nav.no"
	navTokenPath = "/api/publicToken"
	navRoot      = "/api/v1/feed"
	navFirst     = navRoot + "/p"
	navSecond    = navRoot + "/q"
	navEntry     = navRoot + "entry/"
)

const (
	navA          = "00000000-0000-4000-8000-000000000001"
	navB          = "00000000-0000-4000-8000-000000000002"
	navC          = "00000000-0000-4000-8000-000000000003"
	navFirstTime  = " 2027-01-01T10:00:01Z"
	navSecondTime = " 2027-01-01T10:00:02Z"
	navFailures   = "nav_failed_ads"
	navOld        = `{"since":"2026-12-30T12:00:00Z"}`
	navNew        = `{"since":"2027-01-01T12:00:00Z"}`
	navDetail     = `{"ad_content":{"title":"Utvikler"}}`
	navNurse      = `{"ad_content":{"title":"Nurse"}}`
)

func navInput(t *testing.T, send sourceTransport) jobsources.Input {
	t.Helper()
	return jobsources.Input{Client: webrequests.NewClient(send), Plan: searchwords.PlanFor(config.Targets{}), RunStarted: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC), KnownIDs: map[string]bool{}, Places: map[string]string{}}
}

type navSite struct {
	input     jobsources.Input
	directory string
	bodies    map[string]string
	statuses  map[string]int
	paths     []string
	stop      string
	cancel    context.CancelFunc
}

func navSetup(t *testing.T, root string) *navSite {
	t.Helper()
	site := &navSite{directory: t.TempDir(), bodies: map[string]string{navTokenPath: "x eyJ.a-b eyJ.z", navRoot: root, navEntry + navA: navDetail, navEntry + navB: navDetail, navEntry + navC: navDetail}, statuses: map[string]int{}}
	site.input = navInput(t, func(request *http.Request) (*http.Response, error) {
		path := request.URL.RequestURI()
		site.paths = append(site.paths, path)
		authorization, window := "Bearer eyJ.a-b", ""
		if path == navTokenPath {
			authorization = ""
		}
		if path == navRoot {
			window = "Wed, 02 Dec 2026 12:00:00 GMT"
		}
		if request.URL.String() != navHost+path || request.Header.Get("Authorization") != authorization || request.Header.Get("If-Modified-Since") != window {
			t.Errorf("unexpected NAV request %s %v", request.URL, request.Header)
		}
		if path == site.stop {
			site.cancel()
			return nil, context.Canceled
		}
		status := site.statuses[path]
		if status == 0 {
			status = http.StatusOK
		}
		return sourcePage(status, site.bodies[path])
	})
	site.input.Log = logs.New(site.directory, func() time.Time { return site.input.RunStarted })
	return site
}

func (site *navSite) read(t *testing.T) jobsources.Outcome {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	site.cancel = cancel
	places, known := maps.Clone(site.input.Places), maps.Clone(site.input.KnownIDs)
	source := jobsources.Enabled(config.Sources{Nav: true})[0]
	outcome := jobsources.Read(ctx, source, site.input)
	if !maps.Equal(places, site.input.Places) || !maps.Equal(known, site.input.KnownIDs) {
		t.Error("source changed input maps")
	}
	return outcome
}

func (site *navSite) wantPaths(t *testing.T, paths ...string) {
	t.Helper()
	if !slices.Equal(site.paths, append([]string{navTokenPath}, paths...)) {
		t.Fatalf("requests %v, want token then %v", site.paths, paths)
	}
}

func (site *navSite) logText(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(site.directory, "2027-01-01.jsonl"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(body)
}

func (site *navSite) wantEvent(t *testing.T, event string, fields ...string) {
	t.Helper()
	body := site.logText(t)
	for line := range strings.SplitSeq(body, "\n") {
		if strings.Contains(line, `"event":"`+event+`"`) {
			for _, field := range fields {
				if !strings.Contains(line, field) {
					t.Errorf("missing %s in %s", field, line)
				}
			}
			return
		}
	}
	t.Errorf("missing %s in %s", event, body)
}

func navBatch(t *testing.T, outcome jobsources.Outcome, ids ...string) *jobsources.Batch {
	t.Helper()
	batch := outcome.Batch
	if outcome.Err != nil || batch == nil || batch.Source != "nav" || batch.Partial != outcome.Cancelled || batch.ListedIDs != nil {
		t.Fatalf("unexpected outcome %+v batch %+v", outcome, batch)
	}
	var actual []string
	for _, ad := range batch.Ads {
		actual = append(actual, ad.SourceID)
		if ad.ID != "nav:"+ad.SourceID || ad.Source != "nav" {
			t.Errorf("wrong identity %+v", ad)
		}
	}
	if !slices.Equal(actual, ids) {
		t.Fatalf("ads %v, want %v", actual, ids)
	}
	return batch
}

func navFailure(t *testing.T, outcome jobsources.Outcome, reason string) {
	t.Helper()
	failure, ok := errors.AsType[*jobsources.FailedError](outcome.Err)
	if !ok || failure.Reason != reason || failure.Cause == nil || outcome.Cancelled {
		t.Fatalf("unexpected failure %+v", outcome)
	}
	if reason == "nav token failed" {
		if outcome.Batch != nil {
			t.Error("unexpected token batch")
		}
		return
	}
	batch := outcome.Batch
	if batch == nil || batch.Source != "nav" || len(batch.Places)+len(batch.Ads)+len(batch.SeenIDs)+len(batch.Active) != 0 {
		t.Errorf("unexpected failed batch %+v", batch)
	}
}

func navItem(uuid string) string {
	return `{"_feed_entry":{"uuid":"` + uuid + `","title":"Utvikler","status":"ACTIVE","sistEndret":"2027-01-01T10:00:01Z"}}`
}
func navEdit(uuid string) string { return strings.Replace(navItem(uuid), "01Z", "02Z", 1) }
func navPage(address, next string, items ...string) string {
	return `{"feed_url":"` + address + `","next_url":"` + next + `","items":[` + strings.Join(items, ",") + `]}`
}

func navPlaces(t *testing.T, batch *jobsources.Batch, path, marker, failed string) {
	t.Helper()
	want := map[string]string{"nav_position": navHost + path, "nav_marker": marker, navFailures: failed}
	if !maps.Equal(batch.Places, want) {
		t.Errorf("places %v, want %v", batch.Places, want)
	}
}

func navFixture(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile("../../../../messages/fixtures/cli/sources/nav_entry.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
