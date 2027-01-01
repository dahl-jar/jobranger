package jobsourcestests

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

func TestShouldKeepFirstPositionWhenAdsRepeat(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		input.Pending = []ads.Ad{finnAd("4"), {Source: "nav", ID: "nav:8"}, {Source: "finn", ID: "finn:2", URL: "/old"}, finnAd("4")}
		recent := strings.Replace(finnDocs("2", "1", "2", "3", "5", "9"), finnDoc("2")+","+finnDoc("3"), strings.Replace(finnDoc("2"), "Utvikler", "Ny", 1)+","+strings.ReplaceAll(finnDoc("3"), "Utvikler", "Selger"), 1)
		recent = strings.Replace(recent, finnDoc("5"), strings.Replace(finnDoc("5"), "Utvikler", "Senior", 1), 1)
		category := strings.Replace(finnDocs("1", "3", "5", "6", "6"), `"job_title":"Utvikler"`, `"job_title":"Tester"`, 1)
		category = strings.Replace(category, finnDoc("5"), strings.Replace(finnDoc("5"), "Utvikler", "Senior", 1), 1)
		category = strings.Replace(category, finnDoc("3"), strings.ReplaceAll(finnDoc("3"), "Utvikler", "Selger"), 1)
		category = strings.Replace(category, finnDoc("6")+"]", strings.Replace(finnDoc("6"), "Utvikler", "Sist", 1)+"]", 1)
		site.replies = []finnReply{finnSearchHTML(recent, 1, 1), finnSearchHTML(category, 1, 1)}
		site.replies = append(site.replies, slices.Repeat([]finnReply{{body: finnOK}}, 5)...)

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if !slices.Equal(finnIDs(batch), []string{"finn:2", "finn:1", "finn:3", "finn:5", "finn:6"}) || batch.Ads[0].Title != "Ny" || batch.Ads[4].Title != "Sist" {
			t.Errorf("ads %+v", batch.Ads)
		}
		checkFinnLists(t, batch)
		pages := finnPages("finn:4", "finn:2", "finn:1", "finn:3", "finn:5", "finn:6")
		pages[4] = jobsources.AdPage{AdID: "finn:5", Label: new("senior")}
		finnCheckPages(t, batch, pages)
		if !slices.Equal(site.urls, []string{finnRecent + "1", finnCategory + "1", finnURL + "4", finnURL + "2", finnURL + "1", finnURL + "3", finnURL + "6"}) {
			t.Error(site.urls)
		}
	})
}

func TestShouldStopAfterOldAdOnFirstPage(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		docs := `[{"id":9,"published":-1},{"id":1,"published":1,"job_title":"Utvikler"}]`
		site.replies = []finnReply{finnSearchHTML(docs, 1, 3), finnSearch("9")}

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if !slices.Equal(site.urls, []string{finnRecent + "1", finnCategory + "1"}) || !slices.Equal(finnIDs(batch), []string{"finn:1"}) || batch.Finn.WindowStart == nil || !batch.Finn.WindowStart.Equal(time.UnixMilli(-1)) {
			t.Errorf("requests %v ads %v window %v", site.urls, batch.Ads, batch.Finn.WindowStart)
		}
	})
}

func TestShouldContinueAtSavedTime(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		input.Places[finnPlace] = "1970-01-02T00:00:00Z"
		site.replies = []finnReply{finnSearchHTML("[]", 1, 4), finnSearchHTML(`[{"id":1,"published":86400000,"job_title":"Utvikler"}]`, 1, 4), finnSearchHTML(`[{"id":2,"published":86399999,"job_title":"Utvikler"}]`, 1, 4), finnSearch("9")}

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if !slices.Equal(site.urls, []string{finnRecent + "1", finnRecent + "2", finnRecent + "3", finnCategory + "1"}) || !slices.Equal(finnIDs(batch), []string{"finn:1", "finn:2"}) || batch.Places[finnPlace] != finnAdvanced {
			t.Errorf("requests %v batch %+v", site.urls, batch)
		}
	})
}

func TestShouldKeepAdsAtSearchLimits(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		site.replies = slices.Repeat([]finnReply{finnSearchHTML(finnDocs("1"), 1, 51)}, 50)
		site.replies = append(site.replies, slices.Repeat([]finnReply{finnSearchHTML(finnDocs("2"), 1001, 21)}, 20)...)
		site.replies = append(site.replies, finnReply{body: finnOK}, finnReply{body: finnOK})

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if !slices.Equal(finnIDs(batch), []string{"finn:1", "finn:2"}) || batch.Places[finnPlace] != finnAdvanced || batch.Finn.Complete || len(site.urls) != 72 || site.urls[49] != finnRecent+"50" || site.urls[69] != finnCategory+"20" {
			t.Errorf("requests %v lists %+v", site.urls, batch.Finn)
		}
	})
}

func TestShouldFinishCategoryAtEitherBound(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		count, last int
	}{{"should reach count", 50, 5}, {"should reach last", 51, 1}, {"should accept negative count", -1, 2}} {
		t.Run(tc.name, func(t *testing.T) {
			finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
				t.Helper()
				input.Plan.FinnOccupations = []string{"a b", "c+"}
				site.replies = []finnReply{finnSearch(), finnSearchHTML(finnDocs("2"), tc.count, tc.last), {body: finnOK}}

				outcome := finnRead(t.Context(), input)

				batch := finnSuccess(t, outcome)
				if !batch.Finn.Complete || !slices.Equal(site.urls, []string{finnRecent + "1", "https://www.finn.no/job/search?occupation=a%20b&occupation=c%2B&page=1", finnURL + "2"}) {
					t.Errorf("requests %v complete %v", site.urls, batch.Finn.Complete)
				}
			})
		})
	}
}

func TestShouldFlagOlderAdsPerScan(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		input.KnownIDs["finn:2000020"] = true
		site.replies = []finnReply{finnSearch("19", "20", "2000020"), finnSearch("0", "2000001")}
		site.replies = append(site.replies, slices.Repeat([]finnReply{{body: finnOK}}, 4)...)

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		var flagged []string
		for _, ad := range batch.Ads {
			if ad.Republished {
				flagged = append(flagged, ad.ID)
			}
		}
		if len(batch.Ads) != 4 || !slices.Equal(flagged, []string{"finn:19", "finn:0"}) {
			t.Errorf("ads %v flagged %v", batch.Ads, flagged)
		}
	})
}

func TestShouldKeepFinishedSearchWhenAnotherFails(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name             string
		recent, category bool
		ids              []string
		reason           string
	}{
		{"should keep category", true, false, []string{"finn:2"}, "finn recent scan failed"},
		{"should keep recent", false, true, []string{"finn:1"}, "finn category scan failed"},
		{"should discard both", true, true, nil, "finn category scan failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
				t.Helper()
				cause := logs.SourceFailure{Code: logs.HTTPStatus, Status: http.StatusForbidden}
				var events []finnEvent
				for i, failed := range []bool{tc.recent, tc.category} {
					id := []string{"1", "2"}[i]
					if failed {
						site.replies = append(site.replies, finnSearchHTML(finnDocs(id), 101, 2), finnReply{status: http.StatusForbidden})
						events = append(events, finnEvent{Event: []string{"finn.recent.failed", "finn.search.failed"}[i], Level: "error", SourceFailure: cause})
					} else {
						site.replies = append(site.replies, finnSearch(id))
					}
				}
				if len(tc.ids) > 0 {
					site.replies = append(site.replies, finnReply{body: finnOK})
				}

				outcome := finnRead(t.Context(), input)

				failure := finnFailure(t, outcome, tc.reason)
				status, ok := errors.AsType[*webrequests.StatusError](failure.Cause)
				if !ok || status.Status != http.StatusForbidden {
					t.Errorf("cause %v", failure.Cause)
				}
				checkFinishedScan(t, failure.Batch, tc.ids, tc.category, tc.recent)
				finnEvents(t, site, append(events, finnEvent{Event: "source.failed", Level: "error", SourceFailure: cause})...)
			})
		})
	}
}

func TestShouldRejectEmptyCompletedCategory(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		site.replies = []finnReply{finnSearch("1"), finnSearchHTML("[]", 0, 1), {body: finnOK}}

		outcome := finnRead(t.Context(), input)

		failure := finnFailure(t, outcome, "finn category scan returned no ads")
		batch := failure.Batch
		if failure.Cause != nil || batch.Finn.Complete || batch.Places[finnPlace] != finnAdvanced || !slices.Equal(finnIDs(batch), []string{"finn:1"}) {
			t.Errorf("failure %+v batch %+v", failure, batch)
		}
		finnCheckPages(t, batch, finnPages("finn:1"))
		finnEvents(t, site, finnEvent{Event: "source.failed", Level: "error", Code: logs.MissingResult})
	})
}

func TestShouldKeepFinishedWorkWhenStopped(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		before []finnReply
		ids    []string
		pages  []jobsources.AdPage
	}{
		{"should stop during recent", []finnReply{finnSearchHTML(finnDocs("1"), 101, 2)}, nil, nil},
		{"should stop during category", []finnReply{finnSearch("1"), finnSearchHTML(finnDocs("2"), 101, 2)}, []string{"finn:1"}, nil},
		{"should stop during ad", []finnReply{finnSearch("1"), finnSearch("2"), {body: finnOK}}, []string{"finn:1", "finn:2"}, finnPages("finn:1")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
				t.Helper()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				site.replies = append(tc.before, finnReply{cancel: cancel})

				outcome := finnRead(ctx, input)

				batch := outcome.Batch
				if !outcome.Cancelled || outcome.Err != nil || batch == nil || !batch.Partial {
					t.Fatalf("outcome %+v", outcome)
				}
				if !slices.Equal(finnIDs(batch), tc.ids) || batch.Finn.Complete != (len(tc.ids) == 2) || (batch.Places[finnPlace] == finnAdvanced) != (len(tc.ids) > 0) || len(site.urls) != len(tc.before)+1 {
					t.Errorf("batch %+v urls %v", batch, site.urls)
				}
				finnCheckPages(t, batch, tc.pages)
				finnEvents(t, site)
			})
		})
	}
}

func TestShouldContinueAfterPageTimeout(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		input.Pending = []ads.Ad{finnAd("1"), finnAd("2"), finnAd("3"), finnAd("4")}
		input.Pending[0].URL = "/a"
		input.Pending[1].URL = "https://www.finn.no.example.test/a"
		site.replies = []finnReply{finnSearch(), finnSearch("9"), {err: os.ErrDeadlineExceeded}, {err: os.ErrDeadlineExceeded}, {err: os.ErrDeadlineExceeded}, {body: finnOK}}

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if !slices.Equal(site.urls, []string{finnRecent + "1", finnCategory + "1", finnURL + "3", finnURL + "3", finnURL + "3", finnURL + "4"}) {
			t.Error(site.urls)
		}
		finnCheckPages(t, batch, []jobsources.AdPage{{AdID: "finn:1"}, {AdID: "finn:2"}, {AdID: "finn:3"}, {AdID: "finn:4", Description: new("OK")}})
		finnEvents(t, site, finnEvent{Event: "finn.ad_text.failed", Level: "warning", AdID: "finn:3", Code: logs.RequestTimeout})
	})
}

func TestShouldFilterRecentJobTitles(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		page := finnSearchHTML(`[{"id":"1","heading":"IT","job_title":"Baker","canonical_url":"https://www.finn.no/job/1"}]`, 1, 1)
		site.replies = []finnReply{page, page, {body: finnOK}}

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if len(batch.Finn.UnlistedIDs) != 0 || !slices.Equal(finnIDs(batch), []string{"finn:1"}) || batch.JobTitles["finn:1"] != "Baker" {
			t.Fatalf("batch %+v", batch)
		}
	})
}

func checkFinnLists(t *testing.T, batch *jobsources.Batch) {
	t.Helper()
	lists := batch.Finn
	if !slices.Equal(lists.RecentIDs, []string{"finn:2", "finn:1", "finn:3", "finn:5", "finn:9"}) || !slices.Equal(lists.CategoryIDs, []string{"finn:1", "finn:3", "finn:5", "finn:6"}) || !slices.Equal(lists.UnlistedIDs, []string{"finn:2", "finn:1"}) || lists.WindowStart != nil {
		t.Errorf("lists %+v", lists)
	}
	if !maps.Equal(batch.SeenIDs, map[string]bool{"finn:1": true, "finn:2": true, "finn:3": true, "finn:5": true, "finn:6": true, "finn:9": true}) || !maps.Equal(batch.JobTitles, map[string]string{"finn:1": "Tester", "finn:2": "Utvikler", "finn:3": "Selger", "finn:5": "Utvikler", "finn:6": "Utvikler", "finn:9": "Utvikler"}) {
		t.Errorf("seen %v titles %v", batch.SeenIDs, batch.JobTitles)
	}
}

func checkFinishedScan(t *testing.T, batch *jobsources.Batch, ids []string, categoryFailed, recentFailed bool) {
	t.Helper()
	finnCheckPages(t, batch, finnPages(ids...))
	if !slices.Equal(finnIDs(batch), ids) || !slices.Equal(slices.Concat(batch.Finn.RecentIDs, batch.Finn.CategoryIDs), ids) || len(batch.SeenIDs) != len(ids) || len(batch.JobTitles) != len(ids) || batch.Finn.Complete == categoryFailed || (batch.Places[finnPlace] == finnAdvanced) == recentFailed {
		t.Errorf("batch %+v", batch)
	}
	for _, id := range ids {
		if !batch.SeenIDs[id] || batch.JobTitles[id] != "Utvikler" {
			t.Errorf("missing %s", id)
		}
	}
}
