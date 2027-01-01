package jobsourcestests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

var ashbyFeed = config.Feed{Kind: "ashby", Key: "one", Company: "Acme", Board: "one"}

const ashbyJob = `{"id":" 1 ","title":" Cook ","jobUrl":" u ","isListed":true,"address":{"postalAddress":{"addressCountry":"Norway","addressLocality":"Oslo"}}}`

func ashbyJobs(jobs ...string) []byte {
	return []byte(`{"jobs":[` + strings.Join(jobs, ",") + `]}`)
}

func TestShouldListNorwegianBoardJobs(t *testing.T) {
	t.Parallel()
	source, input, _ := readEmployer(t, ashbyFeed, sourceFixture(t, "ashby_board.json"))

	outcome := jobsources.Read(t.Context(), source, input)

	listings := feedListings(t, outcome, 2)
	feedAd(t, listings[0], "ashby:one", "ash-1", "Software Engineer", "https://jobs.ashbyhq.com/example-one/ash-1", "Oslo", "Build Python services.", "2026-08-20T10:00:00+00:00")
	feedAd(t, listings[1], "ashby:one", "ash-2", "Backend Engineer", "https://jobs.ashbyhq.com/example-one/ash-2", "Bergen", "Develop data APIs.", "2026-08-21T12:00:00+00:00")
}

func TestShouldEscapeBoardNames(t *testing.T) {
	t.Parallel()
	feed := ashbyFeed
	feed.Board = "a /+$&=:@"
	source, input, _ := readEmployer(t, feed, nil)
	input.KnownIDs = map[string]bool{"ashby:one:1": true}
	var requests []string
	input.Client = webrequests.NewClient(sourceTransport(func(request *http.Request) (*http.Response, error) {
		requests = append(requests, request.Method+" "+request.URL.String())
		return sourcePage(http.StatusOK, string(ashbyJobs(ashbyJob)))
	}))

	outcome := jobsources.Read(t.Context(), source, input)

	if len(requests) != 1 || requests[0] != "GET https://api.ashbyhq.com/posting-api/job-board/a%20%2F%2B%24%26%3D%3A%40" {
		t.Errorf("board requests: %v", requests)
	}
	listing := feedListings(t, outcome, 1)[0]
	feedAd(t, listing, "ashby:one", "1", "Cook", "u", "Oslo", "", "")
}

func TestShouldPreferNorwegianCities(t *testing.T) {
	t.Parallel()
	withoutAddress := `{"id":"1","title":"Cook","jobUrl":"u","isListed":true}`
	countryOnly := strings.Replace(ashbyJob, `,"addressLocality":"Oslo"`, "", 1)
	foreign := strings.Replace(countryOnly, "Norway", "Sweden", 1)
	for _, tc := range []struct{ name, job, extra, place string }{
		{"should keep Norway without an address", withoutAddress, `,"location":"Norway"`, "Norway"},
		{"should use city without an address", withoutAddress, `,"location":"Oslo, Norway"`, "Oslo"},
		{"should omit foreign location", withoutAddress, `,"location":"London, UK"`, ""},
		{"should prefer Swedish address over location", foreign, `,"location":"Oslo, Norway"`, ""},
		{"should use secondary city without an address", foreign, `,"secondaryLocations":[{"location":"Bergen, Norway"}]`, "Bergen"},
		{"should retain exact cities", ashbyJob, `,"secondaryLocations":[null,{"address":{"addressCountry":"Norge","addressLocality":"Oslo"}},{"address":{"addressCountry":"norway","addressLocality":" oslo "}},{"address":{"addressCountry":"Norge","addressLocality":"Bergen"}}]`, "Oslo, oslo, Bergen"},
		{"should use the primary label", countryOnly, `,"location":" West "`, "West"},
		{"should retain country alone", countryOnly, `,"location":" "`, "Norway"},
		{"should retain nested country", foreign, `,"secondaryLocations":[{"address":{"postalAddress":{"addressCountry":" Norge "}}}]`, "Norge"},
		{"should retain flat country", foreign, `,"secondaryLocations":[{"address":{"addressCountry":"Norge"}}]`, "Norge"},
		{"should omit country codes", strings.Replace(countryOnly, "Norway", "NO", 1), "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source, input, _ := readEmployer(t, ashbyFeed, ashbyJobs(strings.TrimSuffix(tc.job, "}")+tc.extra+"}"))

			outcome := jobsources.Read(t.Context(), source, input)

			if tc.place == "" {
				feedListings(t, outcome, 0)
				return
			}
			listing := feedListings(t, outcome, 1)[0]
			feedAd(t, listing, "ashby:one", "1", "Cook", "u", tc.place, "", "")
		})
	}
}

func TestShouldSkipMalformedJobs(t *testing.T) {
	t.Parallel()
	body := ashbyJobs(ashbyJob, "null", "{}", strings.Replace(ashbyJob, "Cook", "", 1), strings.Replace(ashbyJob, `" u "`, "3", 1),
		strings.Replace(ashbyJob, "true", `"true"`, 1), strings.Replace(ashbyJob, "true", "false", 1))
	source, input, logText := readEmployer(t, ashbyFeed, body)

	outcome := jobsources.Read(t.Context(), source, input)

	feedListings(t, outcome, 1)
	wantSkippedWarning(t, logText(), "ashby.job.skipped", "ashby:one", 5)
}

func wantSkippedWarning(t *testing.T, lines, event, source string, skipped int) {
	t.Helper()
	var warning struct {
		Level, Event, Source string
		Skipped              int
	}
	if err := json.Unmarshal([]byte(lines), &warning); err != nil {
		t.Fatalf("expected one warning: %v: %s", err, lines)
	}
	if warning.Level != "warning" || warning.Event != event || warning.Source != source || warning.Skipped != skipped {
		t.Errorf("expected %s warning for %s with %d skipped: %s", event, source, skipped, lines)
	}
}

func TestShouldRejectBrokenBoards(t *testing.T) {
	t.Parallel()
	const malformed = "ashby returned malformed JSON"
	const missing = "ashby payload has no jobs list"
	for _, tc := range []struct{ name, body, reason string }{
		{"should reject empty bytes", "", malformed},
		{"should reject invalid UTF-8", "{\"jobs\":[\"\xff\"]}", malformed},
		{"should reject trailing commas", `{"jobs":[],}`, malformed},
		{"should reject an array", "[]", missing},
		{"should reject absent jobs", "{}", missing},
		{"should reject null jobs", `{"jobs":null}`, missing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			source, input, logText := readEmployer(t, ashbyFeed, []byte(tc.body))

			outcome := jobsources.Read(t.Context(), source, input)

			feedRejected(t, outcome, logText(), "ashby:one", tc.reason)
		})
	}
}
