package jobsourcestests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	linkedInSearch   = "https://www.linkedin.com/jobs-guest/jobs/api/seeMoreJobPostings/search?keywords="
	linkedInQuery    = "&geoId=103819153&f_TPR=r172800&start="
	linkedInFirst    = linkedInSearch + "Go" + linkedInQuery + "0"
	linkedInNext     = linkedInSearch + "Go" + linkedInQuery + "10"
	linkedInPosting  = "https://www.linkedin.com/jobs-guest/jobs/api/jobPosting/"
	linkedInOne      = linkedInPosting + "4000000001"
	linkedInThree    = linkedInPosting + "4000000003"
	linkedInFour     = linkedInPosting + "4000000004"
	linkedInFirstID  = "linkedin:4000000001"
	linkedInThirdID  = "linkedin:4000000003"
	linkedInBlank    = "<!DOCTYPE html>\n\n<!---->  "
	linkedInTitle    = "Software Engineer &amp; Platform"
	linkedInFailures = "linkedin_failed_ads"
)

type linkedInSite struct {
	urls      []string
	reply     func(*http.Request) (*http.Response, error)
	directory string
}

func (site *linkedInSite) RoundTrip(request *http.Request) (*http.Response, error) {
	site.urls = append(site.urls, request.URL.String())
	if request.Method != http.MethodGet || site.reply == nil {
		return nil, fmt.Errorf("unexpected %s %s", request.Method, request.URL)
	}
	return site.reply(request)
}

func linkedInInput(t *testing.T, site *linkedInSite) jobsources.Input {
	t.Helper()
	site.directory = t.TempDir()
	started := time.Date(2026, 10, 7, 3, 0, 0, 0, time.UTC)
	plan := searchwords.PlanFor(config.Targets{})
	plan.LinkedInKeywords = []string{"Go"}
	return jobsources.Input{
		Client: webrequests.NewClient(site), Plan: plan, RunStarted: started, KnownIDs: map[string]bool{},
		Places: map[string]string{"linkedin_since": "2026-10-05T03:00:00+00:00"}, Log: logs.New(site.directory, func() time.Time { return started }),
	}
}

func linkedInHTML(t *testing.T, name string) string {
	t.Helper()
	return string(sourceFixture(t, "linkedin_"+name+".html"))
}

type linkedInStep struct {
	address string
	status  int
	body    string
}

func linkedInLoad(t *testing.T, site *linkedInSite, input jobsources.Input, stopAt int, steps ...linkedInStep) jobsources.Outcome {
	t.Helper()
	site.urls = nil
	var outcome jobsources.Outcome
	read := func(t *testing.T) {
		t.Helper()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		site.reply = func(request *http.Request) (*http.Response, error) {
			attempt := len(site.urls)
			if attempt > len(steps) {
				return nil, fmt.Errorf("unexpected request %s", request.URL)
			}
			step := steps[attempt-1]
			if attempt == stopAt {
				cancel()
			}
			if step.status == 0 {
				<-request.Context().Done()
				return nil, request.Context().Err()
			}
			return sourcePage(step.status, step.body)
		}
		source := jobsources.Enabled(config.Sources{LinkedIn: true})[0]
		outcome = jobsources.Read(ctx, source, input)
	}
	if len(steps) > 1 {
		synctest.Test(t, read)
	} else {
		read(t)
	}
	var expected []string
	for _, step := range steps {
		expected = append(expected, step.address)
	}
	if !slices.Equal(site.urls, expected) || outcome.Batch == nil {
		t.Fatalf("requests %v, want %v; outcome %+v", site.urls, expected, outcome)
	}
	return outcome
}

func linkedInSuccess(t *testing.T, outcome jobsources.Outcome) *jobsources.Batch {
	t.Helper()
	if outcome.Err != nil || outcome.Cancelled || outcome.Batch.Partial {
		t.Fatalf("unexpected outcome %+v", outcome)
	}
	return outcome.Batch
}

func linkedInLog(t *testing.T, site *linkedInSite) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(site.directory, "2026-10-07.jsonl"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(body)
}

func linkedInCards(t *testing.T) (string, string, string) {
	t.Helper()
	cards := strings.Split(linkedInHTML(t, "search"), "</li>")
	return cards[0], cards[2], strings.ReplaceAll(cards[0], "4000000001", "4000000004")
}

type linkedInWarning struct {
	Event   string `json:"event"`
	Level   string `json:"level"`
	Failure string `json:"failure"`
	Status  int    `json:"status"`
	AdID    string `json:"ad_id"`
}
