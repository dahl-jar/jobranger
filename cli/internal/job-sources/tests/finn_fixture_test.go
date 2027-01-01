package jobsourcestests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	finnRecent   = "https://www.finn.no/job/search?sort=PUBLISHED_DESC&page="
	finnCategory = "https://www.finn.no/job/search?occupation=0.23&page="
	finnURL      = "https://www.finn.no/job/ad/"
	finnOK       = `<div class="import-decoration">OK</div></section>`
	finnPlace    = "finn_recent_since"
	finnAdvanced = "1970-01-07T00:00:00+00:00"
)

type finnSite struct {
	replies   []finnReply
	urls      []string
	directory string
}
type finnReply struct {
	status int
	body   string
	err    error
	cancel context.CancelFunc
}

func (site *finnSite) RoundTrip(request *http.Request) (*http.Response, error) {
	site.urls = append(site.urls, request.URL.String())
	if len(site.replies) == 0 {
		return nil, errors.New("unexpected request")
	}
	reply := site.replies[0]
	site.replies = site.replies[1:]
	if reply.cancel != nil {
		reply.cancel()
		return nil, request.Context().Err()
	}
	if reply.err != nil {
		return nil, reply.err
	}
	if reply.status == 0 {
		reply.status = http.StatusOK
	}
	return &http.Response{StatusCode: reply.status, Body: io.NopCloser(strings.NewReader(reply.body)), Header: make(http.Header), Request: request}, nil
}

func finnInput(t *testing.T, site *finnSite) jobsources.Input {
	t.Helper()
	site.directory = t.TempDir()
	started := time.Date(1970, time.January, 8, 0, 0, 0, 0, time.UTC)
	targets := config.Targets{Subfields: jobroles.Roles(), Limits: config.Limits{Levels: []string{jobroles.Junior, jobroles.Mid, jobroles.NoLevel}}}
	return jobsources.Input{Client: webrequests.NewClient(site), Plan: searchwords.PlanFor(targets), RunStarted: started, KnownIDs: map[string]bool{"finn:9": true}, Places: map[string]string{}, Log: logs.New(site.directory, func() time.Time { return started })}
}

func finnScript(document string) string {
	return "<script nonce='abc' data-react-query-state> \n" + base64.StdEncoding.EncodeToString([]byte(document)) + "\n </script>"
}

func finnQuery(docs string, count, last int) string {
	return fmt.Sprintf(`{"state":{"data":{"docs":%s,"metadata":{"result_size":{"match_count":%d},"paging":{"last":%d}}}}}`, docs, count, last)
}

func finnSearchHTML(docs string, count, last int) finnReply {
	return finnReply{body: finnScript(`{"queries":[` + finnQuery(docs, count, last) + `]}`)}
}

func finnDoc(id string) string {
	return fmt.Sprintf(`{"id":"%s","heading":"Utvikler","job_title":"Utvikler","canonical_url":"%s%s"}`, id, finnURL, id)
}

func finnDocs(ids ...string) string {
	var docs []string
	for _, id := range ids {
		docs = append(docs, finnDoc(id))
	}
	return "[" + strings.Join(docs, ",") + "]"
}
func finnSearch(ids ...string) finnReply { return finnSearchHTML(finnDocs(ids...), 1, 1) }
func finnFixture(t *testing.T, name string) string {
	t.Helper()
	return string(sourceFixture(t, name))
}

func finnReplay(t *testing.T, run func(*testing.T, *finnSite, jobsources.Input)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		site := &finnSite{}
		run(t, site, finnInput(t, site))
	})
}

func finnRead(ctx context.Context, input jobsources.Input) jobsources.Outcome {
	return jobsources.Read(ctx, jobsources.Enabled(config.Sources{Finn: true})[0], input)
}

func finnSuccess(t *testing.T, outcome jobsources.Outcome) *jobsources.Batch {
	t.Helper()
	if outcome.Err != nil || outcome.Cancelled || outcome.Batch == nil {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
	return outcome.Batch
}

func finnIDs(batch *jobsources.Batch) []string {
	var ids []string
	for _, ad := range batch.Ads {
		ids = append(ids, ad.ID)
	}
	return ids
}

func finnAd(id string) ads.Ad {
	return ads.Ad{ID: "finn:" + id, Source: "finn", SourceID: id, Title: "Utvikler", URL: finnURL + id}
}

func finnPages(ids ...string) []jobsources.AdPage {
	var pages []jobsources.AdPage
	for _, id := range ids {
		pages = append(pages, jobsources.AdPage{AdID: id, Description: new("OK")})
	}
	return pages
}

func finnCheckPages(t *testing.T, batch *jobsources.Batch, want []jobsources.AdPage) {
	t.Helper()
	gotJSON, err := json.Marshal(batch.Pages)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("pages %s, want %s", gotJSON, wantJSON)
	}
}

type finnEvent struct {
	Event, Level string
	AdID         string `json:"ad_id"`
	logs.SourceFailure
}

func finnEvents(t *testing.T, site *finnSite, want ...finnEvent) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(site.directory, "1970-01-08.jsonl"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var got []finnEvent
	for line := range strings.Lines(string(body)) {
		var event finnEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		got = append(got, event)
	}
	if !slices.Equal(got, want) {
		t.Errorf("events %+v, want %+v", got, want)
	}
}

func finnFailure(t *testing.T, outcome jobsources.Outcome, reason string) *jobsources.FailedError {
	t.Helper()
	failure, ok := errors.AsType[*jobsources.FailedError](outcome.Err)
	if !ok || failure.Reason != reason || failure.Batch == nil || failure.Batch != outcome.Batch || outcome.Cancelled {
		t.Fatalf("outcome %+v, want %s", outcome, reason)
	}
	return failure
}
