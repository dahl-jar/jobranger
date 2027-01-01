package jobsourcestests

import (
	"strings"
	"testing"

	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
)

func TestShouldNormalizePublicationDates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, text, want string }{
		{"should keep calendar date", "2026-10-20", "2026-10-20"},
		{"should shift to UTC", "2026-10-20T01:00:00+02:00", "2026-10-19T23:00:00+00:00"},
		{"should reject impossible day", "2026-02-30", ""},
		{"should reject words", "today", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			job := strings.TrimSuffix(ashbyJob, "}") + `,"publishedAt":"` + tc.text + `"}`
			source, input, _ := readEmployer(t, ashbyFeed, ashbyJobs(job))

			result := jobsources.Read(t.Context(), source, input)

			if result.Err != nil || result.Batch == nil || len(result.Batch.Ads) != 1 {
				t.Fatalf("Ashby: %+v", result)
			}
			published := result.Batch.Ads[0].Published
			if published == nil && tc.want != "" || published != nil && (tc.want == "" || *published != tc.want) {
				t.Fatalf("unexpected publication for %q, want %q", tc.text, tc.want)
			}
		})
	}
}
