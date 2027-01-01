package jobsourcestests

import (
	"encoding/json"
	"maps"
	"strconv"
	"strings"
	"testing"
	"time"

	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

func TestShouldSearchBeforeOpeningAds(t *testing.T) {
	t.Parallel()
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	input.Plan.LinkedInKeywords = []string{"C++ & Go", "ø"}
	search, posting := linkedInHTML(t, "search"), linkedInHTML(t, "posting")
	var steps []linkedInStep
	for offset := 0; offset <= 90; offset += 10 {
		steps = append(steps, linkedInStep{linkedInSearch + "C%2B%2B%20%26%20Go" + linkedInQuery + strconv.Itoa(offset), 200, search})
	}
	second := linkedInSearch + "%C3%B8" + linkedInQuery
	steps = append(steps, linkedInStep{second + "0", 200, strings.ReplaceAll(search, linkedInTitle, "Sales Assistant")}, linkedInStep{second + "10", 200, linkedInBlank}, linkedInStep{linkedInOne, 200, posting}, linkedInStep{linkedInThree, 200, posting})

	outcome := linkedInLoad(t, site, input, 0, steps...)

	batch := linkedInSuccess(t, outcome)
	if len(batch.Ads) != 2 || batch.Ads[0].Title != "Software Engineer & Platform" {
		t.Errorf("ads %+v", batch.Ads)
	}
}

func TestShouldUseWholeSearchSeconds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, saved, seconds string }{
		{"should search one week without a saved time", "", "604800"},
		{"should search one week with an invalid time", "bad", "604800"},
		{"should search one week with only a date", "2026-10-05", "604800"},
		{"should truncate negative", "2026-10-07T03:00:01.9Z", "-1"},
		{"should allow zero", "2026-10-07T03:00:00Z", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			site := new(linkedInSite)
			input := linkedInInput(t, site)
			delete(input.Places, "linkedin_since")
			if tc.saved != "" {
				input.Places["linkedin_since"] = tc.saved
			}

			outcome := linkedInLoad(t, site, input, 0, linkedInStep{strings.Replace(linkedInFirst, "172800", tc.seconds, 1), 200, linkedInBlank})

			linkedInSuccess(t, outcome)
		})
	}
}

func TestShouldSkipKnownAds(t *testing.T) {
	t.Parallel()
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	input.KnownIDs[linkedInFirstID] = true
	first, _, _ := linkedInCards(t)

	outcome := linkedInLoad(t, site, input, 0, linkedInStep{linkedInFirst, 200, first}, linkedInStep{linkedInNext, 200, linkedInBlank})

	batch := linkedInSuccess(t, outcome)
	if len(batch.SeenIDs) != 0 {
		t.Errorf("seen %v", batch.SeenIDs)
	}
}

func TestShouldSkipSeniorAds(t *testing.T) {
	t.Parallel()
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	input.Plan.SkippedLevels = map[string]bool{"senior": true}
	_, third, _ := linkedInCards(t)

	outcome := linkedInLoad(t, site, input, 0, linkedInStep{linkedInFirst, 200, strings.ReplaceAll(third, "Utvikler", "Senior Software Engineer")}, linkedInStep{linkedInNext, 200, linkedInBlank})

	batch := linkedInSuccess(t, outcome)
	if len(batch.SeenIDs) != 0 {
		t.Errorf("seen %v", batch.SeenIDs)
	}
}

func TestShouldRejectFailedSearch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name             string
		status, attempts int
		failure          string
	}{
		{"should reject login", 200, 1, "invalid_response"}, {"should reject forbidden", 403, 1, "http_status"}, {"should reject rate limit", 429, 3, "http_status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			site := new(linkedInSite)
			steps := []linkedInStep{{linkedInFirst, 200, linkedInHTML(t, "search")}}
			for range tc.attempts {
				steps = append(steps, linkedInStep{linkedInNext, tc.status, "Sign in?token=private"})
			}
			input := linkedInInput(t, site)

			outcome := linkedInLoad(t, site, input, 0, steps...)

			log := linkedInLog(t, site)
			if outcome.Err == nil || outcome.Err.Error() != "linkedin search failed" || len(outcome.Batch.Ads) != 0 || outcome.Batch.Places != nil || outcome.Batch.Partial || outcome.Cancelled {
				t.Errorf("outcome %+v batch %+v", outcome, outcome.Batch)
			}
			checkSearchLog(t, log, tc.failure, tc.status)
		})
	}
}

func TestShouldStopOnPostingRateLimit(t *testing.T) {
	t.Parallel()
	site := new(linkedInSite)
	_, _, fourth := linkedInCards(t)
	limit := linkedInStep{linkedInThree, 429, ""}
	input := linkedInInput(t, site)

	outcome := linkedInLoad(t, site, input, 0, linkedInStep{linkedInFirst, 200, linkedInHTML(t, "search") + fourth}, linkedInStep{linkedInNext, 200, linkedInBlank}, linkedInStep{linkedInOne, 200, linkedInHTML(t, "posting")}, limit, limit, limit)

	log := linkedInLog(t, site)
	if outcome.Err == nil || outcome.Err.Error() != "linkedin posting failed" || outcome.Cancelled || outcome.Batch.Partial || outcome.Batch.Places != nil || len(outcome.Batch.Ads) != 1 || outcome.Batch.Ads[0].ID != linkedInFirstID {
		t.Errorf("outcome %+v batch %+v", outcome, outcome.Batch)
	}
	checkRateLimitLog(t, log)
}

func checkRateLimitLog(t *testing.T, log string) {
	t.Helper()
	if !strings.Contains(log, `"event":"linkedin.posting.failed"`) || !strings.Contains(log, `"ad_id":"linkedin:4000000003"`) || !strings.Contains(log, `"status":429`) {
		t.Errorf("log %s", log)
	}
}

func TestShouldKeepAdsOnCancellation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                string
		stop, status, count int
	}{
		{"should stop searching", 1, 200, 0}, {"should stop opening", 4, 200, 1}, {"should override rate limit", 4, 429, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			site := new(linkedInSite)
			posting := linkedInHTML(t, "posting")
			steps := []linkedInStep{{linkedInFirst, 200, linkedInHTML(t, "search")}, {linkedInNext, 200, linkedInBlank}, {linkedInOne, 200, posting}, {linkedInThree, tc.status, posting}}
			input := linkedInInput(t, site)

			outcome := linkedInLoad(t, site, input, tc.stop, steps[:tc.stop]...)

			batch := outcome.Batch
			if outcome.Err != nil || !outcome.Cancelled || !batch.Partial || batch.Places != nil || len(batch.Ads) != tc.count || tc.count == 1 && batch.Ads[0].ID != linkedInFirstID || linkedInLog(t, site) != "" {
				t.Errorf("outcome %+v batch %+v", outcome, batch)
			}
		})
	}
}

func linkedInTomorrow(site *linkedInSite, input jobsources.Input, batch *jobsources.Batch) jobsources.Input {
	maps.Copy(input.Places, batch.Places)
	input.RunStarted = input.RunStarted.Add(24 * time.Hour)
	input.Client = webrequests.NewClient(site)
	return input
}

func TestShouldAdvanceAfterPostingFailure(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                     string
		status, attempts, logged int
		code                     string
	}{
		{"should retry forbidden", 403, 1, 403, "http_status"},
		{"should retry blocked", 999, 1, 999, "http_status"},
		{"should retry unsupported", 501, 1, 501, "http_status"},
		{"should retry unavailable", 503, 3, 503, "http_status"},
		{"should retry timeout", 0, 3, 0, "timeout"},
		{"should retry login", 200, 1, 0, "invalid_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			site := new(linkedInSite)
			input := linkedInInput(t, site)
			posting := linkedInHTML(t, "posting")
			steps := []linkedInStep{{linkedInFirst, 200, linkedInHTML(t, "search")}, {linkedInNext, 200, linkedInBlank}}
			for range tc.attempts {
				steps = append(steps, linkedInStep{linkedInOne, tc.status, "Sign in"})
			}

			outcome := linkedInLoad(t, site, input, 0, append(steps, linkedInStep{linkedInThree, 200, posting})...)

			batch := linkedInSuccess(t, outcome)
			var saved map[string]map[string]string
			if err := json.Unmarshal([]byte(batch.Places[linkedInFailures]), &saved); err != nil {
				t.Fatal(err)
			}
			expected := map[string]string{"since": "2026-10-07T03:00:00Z", "title": "Software Engineer & Platform", "company": "Org One AS", "location": "Oslo, Oslo, Norway", "published": "2026-10-08"}
			if len(saved) != 1 || !maps.Equal(saved[linkedInFirstID], expected) || batch.Places["linkedin_since"] != "2026-10-06T03:00:00+00:00" || len(batch.Ads) != 1 || batch.Ads[0].ID != linkedInThirdID || !maps.Equal(batch.SeenIDs, map[string]bool{linkedInThirdID: true}) {
				t.Errorf("batch %+v", batch)
			}
			checkPostingWarning(t, linkedInLog(t, site), tc.code, tc.logged)

			input = linkedInTomorrow(site, input, batch)

			recovery := linkedInLoad(t, site, input, 0, linkedInStep{linkedInFirst, 200, linkedInBlank}, linkedInStep{linkedInOne, 200, posting})

			next := linkedInSuccess(t, recovery)
			checkRecoveredPosting(t, next, expected)
		})
	}
}

func TestShouldOpenFreshCardsBeforeSavedAds(t *testing.T) {
	t.Parallel()
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	first, third, fourth := linkedInCards(t)

	outcome := linkedInLoad(t, site, input, 0, linkedInStep{linkedInFirst, 200, fourth + third + first}, linkedInStep{linkedInNext, 200, linkedInBlank}, linkedInStep{linkedInFour, 403, ""}, linkedInStep{linkedInThree, 403, ""}, linkedInStep{linkedInOne, 403, ""})

	batch := linkedInSuccess(t, outcome)

	posting := linkedInHTML(t, "posting")
	fresh := strings.ReplaceAll(fourth, linkedInTitle, "Software Engineer")
	input = linkedInTomorrow(site, input, batch)

	recovery := linkedInLoad(t, site, input, 0, linkedInStep{linkedInFirst, 200, fresh}, linkedInStep{linkedInNext, 200, linkedInBlank}, linkedInStep{linkedInFour, 200, posting}, linkedInStep{linkedInOne, 200, posting}, linkedInStep{linkedInThree, 200, posting})

	next := linkedInSuccess(t, recovery)
	if len(next.Ads) != 3 || next.Ads[0].Title != "Software Engineer" || next.Ads[0].SourceID != "4000000004" || next.Ads[1].ID != linkedInFirstID || next.Ads[2].ID != linkedInThirdID || next.Places[linkedInFailures] != "{}" {
		t.Errorf("recovery %+v", next)
	}
}

func TestShouldRemoveFilteredFailures(t *testing.T) {
	t.Parallel()
	first, _, _ := linkedInCards(t)
	for _, tc := range []struct {
		name  string
		known bool
		steps []linkedInStep
	}{
		{"should forget known", true, []linkedInStep{{linkedInFirst, 200, linkedInBlank}}},
		{"should forget mismatched title", false, []linkedInStep{{linkedInFirst, 200, strings.ReplaceAll(first, linkedInTitle, "Sales Assistant")}, {linkedInNext, 200, linkedInBlank}}},
		{"should forget contract", false, []linkedInStep{{linkedInFirst, 200, linkedInBlank}, {linkedInOne, 200, strings.ReplaceAll(linkedInHTML(t, "posting"), "Full-time", "Contract")}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			site := new(linkedInSite)
			input := linkedInInput(t, site)

			outcome := linkedInLoad(t, site, input, 0, linkedInStep{linkedInFirst, 200, first}, linkedInStep{linkedInNext, 200, linkedInBlank}, linkedInStep{linkedInOne, 403, ""})

			batch := linkedInSuccess(t, outcome)

			input.KnownIDs[linkedInFirstID] = tc.known
			input = linkedInTomorrow(site, input, batch)

			recovery := linkedInLoad(t, site, input, 0, tc.steps...)

			next := linkedInSuccess(t, recovery)
			if batch.Places[linkedInFailures] == "{}" || len(next.Ads) != 0 || len(next.SeenIDs) != 0 || next.Places[linkedInFailures] != "{}" {
				t.Errorf("filtered %+v", next)
			}
		})
	}
}

func checkSearchLog(t *testing.T, log, failure string, status int) {
	t.Helper()
	if !strings.Contains(log, `"event":"source.failed"`) || !strings.Contains(log, `"source":"linkedin"`) || !strings.Contains(log, `"failure":"`+failure+`"`) || status != 200 && !strings.Contains(log, `"status":`+strconv.Itoa(status)) {
		t.Errorf("log %s", log)
	}
	for _, secret := range []string{"Go", "keywords", "token", "private", "Sign in"} {
		if strings.Contains(log, secret) {
			t.Errorf("leaked %s", secret)
		}
	}
}

func checkRecoveredPosting(t *testing.T, next *jobsources.Batch, expected map[string]string) {
	t.Helper()
	if len(next.Ads) != 1 || !maps.Equal(next.SeenIDs, map[string]bool{linkedInFirstID: true}) || next.Places[linkedInFailures] != "{}" || next.Places["linkedin_since"] != "2026-10-07T03:00:00+00:00" {
		t.Fatalf("recovery %+v", next)
	}
	ad := next.Ads[0]
	wantText(t, "ad.Published", ad.Published, expected["published"])
	if ad.ID != linkedInFirstID || ad.Title != expected["title"] || ad.Company != expected["company"] || ad.Location != expected["location"] {
		t.Errorf("recovered %+v", ad)
	}
}

func checkPostingWarning(t *testing.T, log, code string, status int) {
	t.Helper()
	var event linkedInWarning

	if err := json.Unmarshal([]byte(log), &event); err != nil || event != (linkedInWarning{Event: "linkedin.posting.failed", Level: "warning", AdID: linkedInFirstID, Failure: code, Status: status}) {
		t.Errorf("warning %s", log)
	}
}
