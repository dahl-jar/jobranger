package logstests

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/logs"
)

func TestShouldWriteSourceFields(t *testing.T) {
	t.Parallel()
	unavailable := logs.SourceFailure{Code: logs.HTTPStatus, Status: 503}
	invalid := logs.SourceFailure{Code: logs.InvalidResponse, Reason: "missing jobs"}
	status := map[string]any{"failure": "http_status", "status": 503.0}
	adFailure := map[string]any{"ad_id": "nav:1", "failure": "http_status", "status": 503.0}
	source := map[string]any{"source": "nav", "skipped": 2.0}
	for _, tc := range []struct {
		event, level string
		extra        map[string]any
		write        func(*logs.Writer)
	}{
		{"source.crashed", "error", map[string]any{"source": "nav", "failure": "http_status", "status": 503.0}, func(writer *logs.Writer) { writer.SourceCrashed("nav", unavailable) }},
		{"source.deadline_passed", "warning", map[string]any{"source": "nav", "count": 0.0}, func(writer *logs.Writer) { writer.SourceDeadlinePassed("nav", 0) }},
		{"nav.token.failed", "error", status, func(writer *logs.Writer) { writer.NavTokenFailed(unavailable) }},
		{"nav.feed.failed", "error", status, func(writer *logs.Writer) { writer.NavFeedFailed(unavailable) }},
		{"nav.feed.skipped", "warning", map[string]any{"skipped": 2.0}, func(writer *logs.Writer) { writer.NavItemsSkipped(2) }},
		{"nav.entry.failed", "warning", adFailure, func(writer *logs.Writer) { writer.NavEntryFailed("nav:1", unavailable) }},
		{"finn.recent.failed", "error", status, func(writer *logs.Writer) { writer.FinnRecentFailed(unavailable) }},
		{"finn.search.failed", "error", status, func(writer *logs.Writer) { writer.FinnSearchFailed(unavailable) }},
		{"finn.ad_text.failed", "warning", adFailure, func(writer *logs.Writer) { writer.FinnAdTextFailed("nav:1", unavailable) }},
		{"linkedin.posting.failed", "warning", adFailure, func(writer *logs.Writer) { writer.LinkedInPostingFailed("nav:1", unavailable) }},
		{"ashby.job.skipped", "warning", source, func(writer *logs.Writer) { writer.AshbyJobsSkipped("nav", 2) }},
		{"teamtailor.item.skipped", "warning", source, func(writer *logs.Writer) { writer.TeamtailorItemsSkipped("nav", 2) }},
		{"source.failed", "error", map[string]any{"source": "nav", "failure": "invalid_response", "reason": "missing jobs"}, func(writer *logs.Writer) { writer.SourceFailed("nav", invalid) }},
		{"source.page.abandoned", "warning", map[string]any{"source": "nav", "ad_id": "nav:1"}, func(writer *logs.Writer) { writer.PageAbandoned("nav", "nav:1") }},
	} {
		t.Run("should write "+tc.event, func(t *testing.T) {
			t.Parallel()
			directory := t.TempDir()
			writer := logs.New(directory, func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) })
			want := map[string]any{"ts": "2027-01-01T00:00:00+00:00", "level": tc.level, "logger": "commands.run", "event": tc.event, "run_id": nil}
			maps.Copy(want, tc.extra)

			tc.write(writer)

			line, err := os.ReadFile(filepath.Join(directory, "2027-01-01.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(line, &got); err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(got, want) {
				t.Errorf("event = %v, want %v", got, want)
			}
		})
	}
}
