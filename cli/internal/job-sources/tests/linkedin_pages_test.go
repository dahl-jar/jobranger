package jobsourcestests

import (
	"maps"
	"strings"
	"testing"

	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
)

func linkedInPages(search, posting string, addresses ...string) []linkedInStep {
	steps := []linkedInStep{{linkedInFirst, 200, search}, {linkedInNext, 200, linkedInBlank}}
	for _, address := range addresses {
		steps = append(steps, linkedInStep{address, 200, posting})
	}
	return steps
}

func TestShouldReadLinkedInAds(t *testing.T) {
	t.Parallel()
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	steps := linkedInPages(linkedInHTML(t, "search"), linkedInHTML(t, "posting"), linkedInOne, linkedInThree)

	outcome := linkedInLoad(t, site, input, 0, steps...)

	batch := linkedInSuccess(t, outcome)
	if len(batch.Ads) != 2 || batch.Source != "linkedin" || batch.ListedIDs != nil || !maps.Equal(batch.SeenIDs, map[string]bool{linkedInFirstID: true, linkedInThirdID: true}) || batch.Places["linkedin_since"] != "2026-10-06T03:00:00+00:00" {
		t.Fatalf("batch %+v", batch)
	}
	checkLinkedInPostings(t, batch)
	checkLinkedInCards(t, batch)
}

func TestShouldNormalizeLinkedInDate(t *testing.T) {
	t.Parallel()
	first, _, _ := linkedInCards(t)
	search := strings.ReplaceAll(first, "2026-10-08", "2026-10-20T01:00:00+02:00")
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	steps := linkedInPages(search, linkedInHTML(t, "posting"), linkedInOne)

	outcome := linkedInLoad(t, site, input, 0, steps...)

	batch := linkedInSuccess(t, outcome)
	if len(batch.Ads) != 1 || batch.Ads[0].Published == nil || *batch.Ads[0].Published != "2026-10-19T23:00:00+00:00" {
		t.Errorf("date %+v", batch.Ads)
	}
}

func TestShouldEndCardsAtAnyEntity(t *testing.T) {
	t.Parallel()
	first, third, _ := linkedInCards(t)
	search := "data-entity-urn=\"urn:li:jobPosting:7\"" + strings.ReplaceAll(first, "</h3>", "</h3>data-entity-urn=\"other\"") + third
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	steps := linkedInPages(search, linkedInHTML(t, "posting"), linkedInOne, linkedInThree)

	outcome := linkedInLoad(t, site, input, 0, steps...)

	batch := linkedInSuccess(t, outcome)
	if len(batch.Ads) != 2 || batch.Ads[0].Company != "" || batch.Ads[0].Location != "" || batch.Ads[0].Published != nil || batch.Ads[1].Company != "Org Two AS" {
		t.Errorf("cards %+v", batch.Ads)
	}
}

func TestShouldUseLastEmploymentType(t *testing.T) {
	t.Parallel()
	posting := linkedInHTML(t, "posting")
	duplicate := "<h3 class=\"description__job-criteria-subheader\">Employment type</h3>\n<span class=\"description__job-criteria-text\">Contract</span>"
	for _, tc := range []struct {
		name, body string
		keep       bool
	}{
		{"should keep ads with an internship employment type", strings.ReplaceAll(posting, "Full-time", "Internship"), true},
		{"should keep ads with a temporary employment type", strings.ReplaceAll(posting, "Full-time", "Temporary"), true},
		{"should keep ads with an empty employment type", strings.ReplaceAll(posting, "Full-time", ""), true},
		{"should keep ads without an employment type", strings.ReplaceAll(posting, "Employment type", "Job function"), true},
		{"should drop ads with a part-time employment type", strings.ReplaceAll(posting, "Full-time", "Part-time"), false},
		{"should drop ads with a contract employment type", strings.ReplaceAll(posting, "Full-time", "Contract"), false},
		{"should drop ads with a lowercase full-time employment type", strings.ReplaceAll(posting, "Full-time", "full-time"), false},
		{"should drop ads with contract as the last employment type", posting + duplicate, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			site := new(linkedInSite)
			input := linkedInInput(t, site)
			steps := linkedInPages(linkedInHTML(t, "search"), tc.body, linkedInOne, linkedInThree)

			outcome := linkedInLoad(t, site, input, 0, steps...)

			batch := linkedInSuccess(t, outcome)
			expected := 0
			if tc.keep {
				expected = 2
			}
			if len(batch.Ads) != expected || len(batch.SeenIDs) != expected || batch.Places[linkedInFailures] != "{}" {
				t.Errorf("batch %+v", batch)
			}
		})
	}
}

func TestShouldKeepEmptyDescriptions(t *testing.T) {
	t.Parallel()
	first, _, _ := linkedInCards(t)
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	steps := linkedInPages(first, "<div class=\"show-more-less-html__markup\"><br></div>", linkedInOne)

	outcome := linkedInLoad(t, site, input, 0, steps...)

	batch := linkedInSuccess(t, outcome)
	if len(batch.Ads) != 1 || batch.Ads[0].Description == nil || *batch.Ads[0].Description != "" || batch.Places[linkedInFailures] != "{}" {
		t.Errorf("batch %+v", batch)
	}
}

func TestShouldDecodeBothPages(t *testing.T) {
	t.Parallel()
	first, _, _ := linkedInCards(t)
	site := new(linkedInSite)
	input := linkedInInput(t, site)
	steps := linkedInPages(strings.ReplaceAll(first, "Org One AS", "\xe2\x82"), "<div class=\"show-more-less-html__markup\"><b>Go</b>.\xe2\x82<div>x</div>y</div>", linkedInOne)

	outcome := linkedInLoad(t, site, input, 0, steps...)

	batch := linkedInSuccess(t, outcome)
	if len(batch.Ads) != 1 || batch.Ads[0].Company != "�" || batch.Ads[0].Description == nil || *batch.Ads[0].Description != "Go.� x" {
		t.Errorf("ads %+v", batch.Ads)
	}
}

func checkLinkedInCards(t *testing.T, batch *jobsources.Batch) {
	t.Helper()
	first, third := batch.Ads[0], batch.Ads[1]
	wantText(t, "first.Published", first.Published, "2026-10-08")
	if first.Title != "Software Engineer & Platform" || first.Company != "Org One AS" || first.Location != "Oslo, Oslo, Norway" || third.Title != "Utvikler" || third.Company != "Org Two AS" || third.Location != "Norway" || third.Published != nil {
		t.Errorf("cards %+v", batch.Ads)
	}
}

func checkLinkedInPostings(t *testing.T, batch *jobsources.Batch) {
	t.Helper()
	const description = "About Org One: Build backend services in Java & Kotlin. Bachelor's degree in computer science 0-2 years of experience"
	for i, digits := range []string{"4000000001", "4000000003"} {
		ad := batch.Ads[i]
		address := "https://www.linkedin.com/jobs/view/" + digits
		wantText(t, "ad.ApplyURL", ad.ApplyURL, address)
		wantText(t, "ad.Description", ad.Description, description)
		if ad.ID != "linkedin:"+digits || ad.Source != "linkedin" || ad.SourceID != digits || ad.URL != address {
			t.Errorf("posting %s: %+v", digits, ad)
		}
	}
}
