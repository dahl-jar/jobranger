package jobsourcestests

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
)

func TestShouldReadSavedFinnPages(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		site.replies = []finnReply{finnSearch(), {body: finnFixture(t, "finn_search.html")}, finnSearchHTML("[]", 542, 2), {body: finnFixture(t, "finn_ad.html")}, {body: finnFixture(t, "finn_ad_imported.html")}}
		site.replies = append(site.replies, slices.Repeat([]finnReply{{body: finnOK}}, 48)...)
		var ids []string
		for i := 1; i <= 50; i++ {
			ids = append(ids, fmt.Sprintf("finn:%d", 400000000+i))
		}

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if !slices.Equal(batch.Finn.CategoryIDs, ids) || !slices.Equal(finnIDs(batch), ids) || len(batch.Pages) != 50 {
			t.Fatalf("ids %v ads %v pages %d", batch.Finn.CategoryIDs, finnIDs(batch), len(batch.Pages))
		}
		checkFirstFinnAd(t, batch)
		for i, prefix := range []string{"Vil du starte utviklerkarrieren med å bygge nettbutikker?", "Vil du skrive masteroppgave hos oss?"} {
			page := batch.Pages[i]
			if page.AdID != ids[i] || page.Description == nil || !strings.HasPrefix(*page.Description, prefix) || page.ApplyURL != nil {
				t.Errorf("page %+v, want prefix %q", page, prefix)
			}
		}
	})
}

func TestShouldReadFirstQueryWithDocs(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		document := `{"queries":[{},` + finnQuery(`[{"id":1},{"id":"2"}]`, 1, 1) + "," + finnQuery(`[{"id":3}]`, 1, 1) + "]}"
		site.replies = []finnReply{finnSearch(), {body: finnScript(document)}}

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if !slices.Equal(batch.Finn.CategoryIDs, []string{"finn:1", "finn:2"}) {
			t.Error(batch.Finn.CategoryIDs)
		}
	})
}

func TestShouldRejectBrokenSearchPages(t *testing.T) {
	t.Parallel()
	valid := `{"queries":[` + finnQuery("[]", 1, 1) + "]}"
	for _, tc := range []struct{ name, body, reason string }{
		{"should require script", "<html>", "data-react-query-state script tag not found"},
		{"should reject interior space", "<script data-react-query-state>e3 0=</script>", "react-query state is not base64"},
		{"should reject invalid encoding", finnScript("\xff"), "json body is not UTF-8"},
		{"should reject incomplete JSON", finnScript("{"), "invalid react-query JSON"},
		{"should require query", finnScript("{}"), "no query with docs found in react-query state"},
		{"should require metadata", finnScript(strings.Replace(valid, "metadata", "other", 1)), "search state has no metadata"},
		{"should require result size", finnScript(strings.Replace(valid, "result_size", "other", 1)), "search state has no result_size"},
		{"should require integer count", finnScript(strings.Replace(valid, `"match_count":1`, `"match_count":50.0`, 1)), "search state match_count is not a whole number"},
		{"should require paging", finnScript(strings.Replace(valid, "paging", "other", 1)), "search state has no paging"},
		{"should reject last overflow", finnScript(strings.Replace(valid, `"last":1`, `"last":2147483648`, 1)), "search state last is not a whole number"},
		{"should reject null docs", finnSearchHTML("null", 1, 1).body, "docs is not a list"},
		{"should reject scalar", finnSearchHTML("[1]", 1, 1).body, "search doc has no id"},
		{"should reject empty ID", finnSearchHTML(`[{"id":""}]`, 1, 1).body, "search doc has no id"},
		{"should reject ID with text", finnSearchHTML(`[{"id":"12x"}]`, 1, 1).body, "search doc has no id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
				t.Helper()
				site.replies = []finnReply{finnSearch(), {body: tc.body}}

				outcome := finnRead(t.Context(), input)

				failure := finnFailure(t, outcome, "finn category scan failed")
				if failure.Cause == nil || failure.Cause.Error() != tc.reason {
					t.Errorf("cause %v, want %q", failure.Cause, tc.reason)
				}
				cause := logs.SourceFailure{Code: logs.InvalidResponse, Reason: tc.reason}
				finnEvents(t, site, finnEvent{Event: "finn.search.failed", Level: "error", SourceFailure: cause}, finnEvent{Event: "source.failed", Level: "error", SourceFailure: cause})
			})
		})
	}
}

func TestShouldReadWholeMilliseconds(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		docs := `[{"id":1,"published":0,"deadline":1},{"id":2,"published":1.5,"deadline":1e3},{"id":3,"published":"0","deadline":253402300800000}]`
		site.replies = []finnReply{finnSearch(), finnSearchHTML(docs, 1, 1)}

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		if len(batch.Ads) != 3 {
			t.Fatal(batch.Ads)
		}
		first := batch.Ads[0]
		if first.Published == nil || *first.Published != "1970-01-01T00:00:00+00:00" || first.Deadline == nil || *first.Deadline != "1970-01-01T00:00:00.001000+00:00" {
			t.Errorf("ad %+v", first)
		}
		for _, ad := range batch.Ads[1:] {
			if ad.Published != nil || ad.Deadline != nil {
				t.Errorf("unexpected date %+v", ad)
			}
		}
	})
}

func TestShouldKeepWholeApplicationLink(t *testing.T) {
	t.Parallel()
	const description = `<script type="application/ld+json">{</script><script type="application/ld+json">[{"@type":"JobPosting","description":"<b>A</b>. &amp;amp;"}]</script>` + finnOK
	const start = `\"applicationUrl\",\"https://a.test/?x=%26`
	const end = `y=2#f\"\"applicationUrl\",\"https://b.test/\"`
	const link = "https://a.test/?x=%26&y=2#f"
	for _, tc := range []struct {
		name, suffix string
		want         *string
	}{
		{"should decode once escaped", `\u0026` + end, new(link)},
		{"should decode twice escaped", `\\u0026` + end, new(link)},
		{"should reject invalid first escape", `\q` + end, nil},
		{"should reject invalid second escape", `\\q` + end, nil},
		{"should require closing quote", `\u0026y=2#f`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := description + start + tc.suffix
			finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
				t.Helper()
				site.replies = []finnReply{finnSearch("1"), finnSearch("9"), {body: body}}

				outcome := finnRead(t.Context(), input)

				batch := finnSuccess(t, outcome)
				finnCheckPages(t, batch, []jobsources.AdPage{{AdID: "finn:1", Description: new("A. &amp;"), ApplyURL: tc.want}})
				finnEvents(t, site)
			})
		})
	}
}

func TestShouldDropLinkWhenDescriptionIsMissing(t *testing.T) {
	finnReplay(t, func(t *testing.T, site *finnSite, input jobsources.Input) {
		t.Helper()
		body := `\"applicationUrl\",\"https://a.test/\"<script type="application/ld+json">{"@type":"JobPosting","description":"X"}</script><div class="import-decoration"></div></section>` + finnOK
		site.replies = []finnReply{finnSearch("1"), finnSearch("9"), {body: body}}

		outcome := finnRead(t.Context(), input)

		batch := finnSuccess(t, outcome)
		finnCheckPages(t, batch, []jobsources.AdPage{{AdID: "finn:1"}})
		finnEvents(t, site, finnEvent{Event: "finn.ad_text.failed", Level: "warning", AdID: "finn:1", Code: logs.InvalidResponse, Reason: "no JobPosting ld+json or import-decoration text found"})
	})
}

func checkFirstFinnAd(t *testing.T, batch *jobsources.Batch) {
	t.Helper()
	first := batch.Ads[0]
	wantText(t, "first.Published", first.Published, "2026-08-19T07:20:50+00:00")
	wantText(t, "first.Deadline", first.Deadline, "2026-09-13T21:59:59.999000+00:00")
	if first.Title != "Utvikler 1" || first.Company != "Org One AS" || first.Location != "Bergen" {
		t.Errorf("first ad %+v", first)
	}
}
