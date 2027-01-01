package matchingtests

import (
	"slices"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/matching"
)

func TestShouldKeepDirectAdWithCurrentMatch(t *testing.T) {
	t.Parallel()
	first := matching.RatedAd{
		ID: "a", Source: "ashby:a", Description: new("x"), Label: new("senior"),
		ApplyURL: new(""), Published: new("2026-11-02"), Assessment: new("old"), AssessmentVersion: new("old"),
	}
	second := matching.RatedAd{
		ID: "b", Source: "finn", Description: new("long"), Label: new("lead"),
		ApplyURL: new("b"), Published: new("2026-11-01"), Deadline: new("2027-01-01"), ApplyStatus: new("expired"),
		RoleType: new("backend"), Summary: new("Go"), DisplayTitle: new("Dev"), IsProgrammingJob: new(true),
		Technologies: []string{"Go"}, Requirements: []string{"SQL"}, RequiresMaster: true, Republished: true,
		Assessment: new(`{"status":"strong","reason":"fit","version":"v","evidence":["job"],"gaps":[],"blockers":[],"is_low_code":false,"required_experience_years":null}`), AssessmentVersion: new("v"),
		Match: &matching.Match{Status: "strong", Reason: "fit", Version: "v", Evidence: []string{"job"}, Gaps: []string{}, Blockers: []string{}},
	}
	group := []matching.RatedAd{first, second}
	want := second
	want.ID, want.Source = "a", "ashby:a"

	got := matching.Preferred(group, "v")

	if !sameAd(got, want) {
		t.Errorf("preferred = %+v, want %+v", got, want)
	}
	if !sameAd(group[0], first) || !sameAd(group[1], second) {
		t.Error("preferred changed the input group")
	}
}

func TestShouldPreferBlockedCurrentMatches(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		match matching.Match
	}{
		{"should prefer a current unsuitable match", matching.Match{Status: "unsuitable"}},
		{"should prefer a current low code match", matching.Match{Status: "strong", LowCode: true}},
		{"should prefer a current match with blockers", matching.Match{Status: "strong", Blockers: []string{"x"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			first := programmingAd()
			first.Technologies = []string{"Go"}
			second := matching.RatedAd{Match: &tc.match}
			for _, version := range []string{"v", "old"} {
				second.Match.Version = version
				want := second.Match
				if version == "old" {
					want = first.Match
				}

				got := matching.Preferred([]matching.RatedAd{first, second}, "v")

				if !sameMatch(got.Match, want) {
					t.Errorf("version %s: match = %+v, want %+v", version, got.Match, want)
				}
			}
		})
	}
}

func TestShouldBreakClassificationTiesInOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		requirements []string
		title        *string
		reason       string
	}{
		{"should prefer more requirements", []string{"SQL"}, nil, "B"},
		{"should prefer a nonempty display title", nil, new("Dev"), "B"},
		{"should prefer the longer description for a blank title", nil, new(""), "A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			first, second := programmingAd(), programmingAd()
			first.Match.Reason, second.Match.Reason = "A", "B"
			first.Description, second.Description = new("aa"), new("b")
			first.Label, second.Label = new("senior"), new("junior")
			second.Requirements, second.DisplayTitle = tc.requirements, tc.title

			got := matching.Preferred([]matching.RatedAd{first, second}, "v")

			if got.Match == nil || got.Match.Reason != tc.reason || got.Label == nil || *got.Label != "senior" {
				t.Errorf("match = %+v, label = %v, want %s and senior", got.Match, got.Label, tc.reason)
			}
		})
	}
}

func TestShouldKeepTheMatchWithMoreListedSkills(t *testing.T) {
	t.Parallel()
	first, second := programmingAd(), programmingAd()
	first.Technologies = []string{"Go"}
	first.Requirements = []string{"SQL"}
	second.Technologies = []string{"Go"}
	first.Match.Reason, second.Match.Reason = "A", "B"

	got := matching.Preferred([]matching.RatedAd{first, second}, "v")

	if !sameMatch(got.Match, first.Match) {
		t.Errorf("match = %+v, want %+v", got.Match, first.Match)
	}
}

func TestShouldPreferTheHighestLabel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		first *string
		want  string
	}{
		{"should keep lead over a later senior label", new("lead"), "lead"},
		{"should use senior when the first label is missing", nil, "senior"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			first, second := programmingAd(), programmingAd()
			first.Label, second.Label = tc.first, new("senior")

			got := matching.Preferred([]matching.RatedAd{first, second}, "v")

			if got.Label == nil || *got.Label != tc.want {
				t.Errorf("label = %v, want %s", got.Label, tc.want)
			}
		})
	}
}

func TestShouldReturnNoAdForAnEmptyGroup(t *testing.T) {
	t.Parallel()

	got := matching.Preferred(nil, "v")

	if !sameAd(got, matching.RatedAd{}) {
		t.Errorf("empty group = %+v, want zero", got)
	}
}

func TestShouldKeepFirstAdOnTies(t *testing.T) {
	t.Parallel()
	first := matching.RatedAd{
		Source: "teamtailor:a", Description: new("ab"),
		ApplyURL: new("a"), ApplyStatus: new("active"), Label: new("junior"),
	}
	second := matching.RatedAd{
		Source: "ashby:b", Description: new("øø"),
		ApplyURL: new("b"), ApplyStatus: new("other"),
	}

	got := matching.Preferred([]matching.RatedAd{first, second}, "v")

	if !sameAd(got, first) {
		t.Errorf("tie = %+v, want %+v", got, first)
	}

	first.ApplyURL, second.ApplyURL = new(""), nil
	first.Published, second.Published = new(""), new("later")
	first.Deadline, second.Deadline = new("\uE000"), new("\U00010000")
	want := first
	want.ApplyURL, want.Published, want.Deadline = nil, second.Published, second.Deadline

	got = matching.Preferred([]matching.RatedAd{first, second}, "v")

	if !sameAd(got, want) {
		t.Errorf("merged = %+v, want %+v", got, want)
	}
}

func sameList(left, right []string) bool {
	return (left == nil) == (right == nil) && slices.Equal(left, right)
}

func sameMatch(left, right *matching.Match) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.Status == right.Status && left.Reason == right.Reason && left.Version == right.Version &&
		left.LowCode == right.LowCode && sameValue(left.RequiredYears, right.RequiredYears) &&
		sameList(left.Evidence, right.Evidence) && sameList(left.Gaps, right.Gaps) && sameList(left.Blockers, right.Blockers)
}

func sameAd(a, b matching.RatedAd) bool {
	return samePosting(a, b) && sameClassification(a, b) && sameHistory(a, b) && sameMatch(a.Match, b.Match)
}

func samePosting(a, b matching.RatedAd) bool {
	return a.ID == b.ID && a.Source == b.Source && a.SourceID == b.SourceID && a.Title == b.Title &&
		a.Company == b.Company && a.Location == b.Location && a.URL == b.URL &&
		sameValue(a.Description, b.Description)
}

func sameClassification(a, b matching.RatedAd) bool {
	return a.RequiresMaster == b.RequiresMaster && sameValue(a.Label, b.Label) &&
		sameValue(a.Summary, b.Summary) && sameValue(a.IsProgrammingJob, b.IsProgrammingJob) &&
		sameValue(a.DisplayTitle, b.DisplayTitle) && sameValue(a.RoleType, b.RoleType) &&
		sameList(a.Technologies, b.Technologies) && sameList(a.Requirements, b.Requirements) &&
		sameValue(a.Assessment, b.Assessment) && sameValue(a.AssessmentVersion, b.AssessmentVersion)
}

func sameHistory(a, b matching.RatedAd) bool {
	return a.Republished == b.Republished &&
		sameValue(a.Published, b.Published) && sameValue(a.Deadline, b.Deadline) &&
		sameValue(a.ApplyURL, b.ApplyURL) && sameValue(a.ApplyStatus, b.ApplyStatus) &&
		sameValue(a.ApplyCheckedAt, b.ApplyCheckedAt) && sameValue(a.FirstSeen, b.FirstSeen) &&
		sameValue(a.ClosedAt, b.ClosedAt) && sameValue(a.FirstClassifiedAt, b.FirstClassifiedAt)
}
