package configtests

import (
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const profile = "profile: {path: ~/cv}\n"

func TestShouldApplyDefaultsToHomeRelativeProfile(t *testing.T) {
	t.Parallel()

	got := parse(t, profile)

	if got.Profile != (config.Profile{Path: home + "/cv"}) || got.Language != "" {
		t.Errorf("profile = %+v, language = %q", got.Profile, got.Language)
	}
	wantDefaultTargets(t, got.Targets)
	wantDefaultSources(t, got.Sources)
	if !slices.Equal(got.Schedule.Times, []string{"03:00", "15:00"}) || got.Model != (config.Model{OllamaURL: "http://localhost:11434"}) || got.Notify != (config.Notify{Website: true, Email: config.Email{Via: "smtp"}}) {
		t.Errorf("defaults = %+v", got)
	}
}

func wantDefaultTargets(t *testing.T, targets config.Targets) {
	t.Helper()
	if !targets.Relocate || len(targets.Places) != 0 || len(targets.Subfields) != 0 || !targets.Limits.HideMasters || !slices.Equal(targets.Limits.Levels, []string{"junior", "mid", "none"}) || !slices.Equal(targets.Limits.Years, []string{"0-1", "1-3"}) {
		t.Errorf("default targets = %+v", targets)
	}
}

func wantDefaultSources(t *testing.T, sources config.Sources) {
	t.Helper()
	if !sources.Nav || !sources.Employers || sources.Finn || sources.LinkedIn || len(sources.EmployerFeeds) != 0 {
		t.Errorf("default sources = %+v", sources)
	}
}

func TestShouldKeepExplicitEmptyLimits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, levels string
		want         []string
	}{
		{"should keep empty levels", "[]", []string{}},
		{"should sort distinct levels", "[senior, lead, senior]", []string{"lead", "senior"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := profile + "targets:\n  limits: {levels: " + tc.levels + ", years: [6+, 1-3, 6+]}\n  places: [' Oslo ', OSLO, ' ', Bergen]"

			settings := parse(t, text)

			got := settings.Targets
			if got.Limits.Levels == nil || !slices.Equal(got.Limits.Levels, tc.want) || !slices.Equal(got.Limits.Years, []string{"1-3", "6+"}) || !slices.Equal(got.Places, []string{"Oslo", "Bergen"}) {
				t.Errorf("targets = %+v, want levels %v, years [1-3 6+], places [Oslo Bergen]", got, tc.want)
			}
		})
	}
}

func TestShouldDropFeedWithoutKind(t *testing.T) {
	t.Parallel()
	fixture, err := os.ReadFile("../../../../dotnet/cli/tests/Jobranger.Cli.Tests/TestData/Config/default.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(fixture), "employer_feeds: []", "employer_feeds: [{key: k, company: A, board: a}, {kind: ashby, key: x, company: B, board: b}]", 1)

	settings := parse(t, text)

	got := settings.Sources.EmployerFeeds
	want := []config.Feed{{Kind: "ashby", Key: "x", Company: "B", Board: "b"}}
	if !slices.Equal(got, want) {
		t.Errorf("feeds = %v, want %v", got, want)
	}
}

func TestShouldPreserveProblemOrder(t *testing.T) {
	t.Parallel()
	text := profile + "other: x\ntargets: {limits: {levels: [[], invalid]}, places: null}\nnotify: {email: {on: true, sender: bad}}"

	_, err := config.Parse(text, fileName, home)

	wantProblems(t, err,
		config.Problem{Location: "other", Kind: config.UnknownKey},
		config.Problem{Location: "targets.limits.levels.0", Kind: config.NotText},
		config.Problem{Location: "targets.limits.levels.0", Kind: config.NotChoice, Allowed: []string{"junior", "mid", "senior", "lead", "none"}},
		config.Problem{Location: "targets.places", Kind: config.NotList},
		config.Problem{Location: "notify.email.sender", Kind: config.NotSender},
		config.Problem{Location: "notify.email", Kind: config.AddressMissing},
		config.Problem{Location: "notify.email", Kind: config.SMTPURLMissing})
}

func TestShouldDistinguishMissingPriceFromBlank(t *testing.T) {
	t.Parallel()
	text := "profile: {path: []}\nmodel: {price: {input_per_mtok: '', output_per_mtok: null}}"

	_, err := config.Parse(text, fileName, home)

	wantProblems(t, err,
		config.Problem{Location: "profile.path", Kind: config.NotText},
		config.Problem{Location: "model.price.input_per_mtok", Kind: config.NotNumber},
		config.Problem{Location: "model.price.output_per_mtok", Kind: config.Required})
}

func TestShouldRoundBeforeRangeValidation(t *testing.T) {
	t.Parallel()
	const prefix = profile + "model:\n  monthly_limit_usd: "
	for _, tc := range []struct{ name, value, want string }{
		{"should accept maximum", "1e6", "1000000"},
		{"should round tiny negative to zero", "-1e-40", "0"},
		{"should round halfway to even", "2.5e-28", "0.0000000000000000000000000002"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := prefix + tc.value

			settings := parse(t, text)

			got := settings.Model.MonthlyLimitUSD
			want, ok := new(big.Rat).SetString(tc.want)
			if !ok || got == nil || got.Cmp(want) != 0 {
				t.Errorf("amount = %v, want %s", got, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name, value string
		kind        config.Kind
	}{
		{"should reject overflow", "1e29", config.NotNumber},
		{"should reject separators", "1_0", config.NotNumber},
		{"should reject excess below float precision", "1000000.00000000001", config.AmountOutOfRange},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := prefix + tc.value

			_, err := config.Parse(text, fileName, home)

			wantProblems(t, err, config.Problem{Location: "model.monthly_limit_usd", Kind: tc.kind})
		})
	}
}

const schedule = profile + "schedule: {times: "

func TestShouldAllowTwoHoursAcrossMidnight(t *testing.T) {
	t.Parallel()
	text := schedule + "['23:15', '01:15']}"

	settings := parse(t, text)

	if got := settings.Schedule.Times; !slices.Equal(got, []string{"23:15", "01:15"}) {
		t.Errorf("times = %v, want [23:15 01:15]", got)
	}
}

func TestShouldRejectInvalidRunTimes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, times string
		problems    []config.Problem
	}{
		{"should reject hour 24", "['24:00']", []config.Problem{{Location: "schedule.times.0", Kind: config.RunTimeFormat}}},
		{"should reject minute 60", "['12:60']", []config.Problem{{Location: "schedule.times.0", Kind: config.RunTimeFormat}}},
		{"should report short midnight gap after bad time", "[bad, '23:15', '01:14']", []config.Problem{{Location: "schedule.times.0", Kind: config.RunTimeFormat}, {Location: "schedule.times", Kind: config.RunTimesTooClose}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := schedule + tc.times + "}"

			_, err := config.Parse(text, fileName, home)

			wantProblems(t, err, tc.problems...)
		})
	}
}

const ollama = profile + "model:\n  ollama_url: "

func TestShouldNormalizeOllamaRoot(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, url, want string }{
		{"should strip version and default port", "HTTPS://User@EXAMPLE.org:443/a/../base/v1/v1/?a=1#frag", "https://User@example.org/base?a=1#frag"},
		{"should preserve IPv6 brackets", "http://[::1]:11434", "http://[::1]:11434"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := ollama + "'" + tc.url + "'"

			settings := parse(t, text)

			if got := settings.Model.OllamaURL; got != tc.want {
				t.Errorf("Ollama root = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShouldRejectOutOfRangeOllamaPort(t *testing.T) {
	t.Parallel()
	text := ollama + "http://localhost:99999"

	_, err := config.Parse(text, fileName, home)

	wantProblems(t, err, config.Problem{Location: "model.ollama_url", Kind: config.NotOllamaURL})
}

const email = profile + "notify:\n  email:\n    "

func TestShouldValidateSenderAlphabet(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, value, want string }{
		{"should allow quoted punctuation", "'\"A, B\" <a@b.no>'", "\"A, B\" <a@b.no>"},
		{"should allow accented letters", "'Åse <a@b.no>'", "Åse <a@b.no>"},
		{"should reject supplementary letter", "\"\\U00010400 <a@b.no>\"", ""},
		{"should reject leading space", "' A <a@b.no>'", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := email + "sender: " + tc.value

			settings, err := config.Parse(text, fileName, home)

			if tc.want == "" {
				wantProblems(t, err, config.Problem{Location: "notify.email.sender", Kind: config.NotSender})
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := settings.Notify.Email.Sender; got == nil || *got != tc.want {
				t.Errorf("sender = %v, want %q", got, tc.want)
			}
		})
	}
}

func TestShouldAcceptInternationalMailHosts(t *testing.T) {
	t.Parallel()
	text := email + "address: a@blå.no\n    smtp_url: smtps://[::1]:465/"

	settings := parse(t, text)

	got := settings.Notify.Email
	if got.Address == nil || *got.Address != "a@blå.no" || got.SMTPURL == nil || *got.SMTPURL != "smtps://[::1]:465/" {
		t.Errorf("unexpected mail settings %+v", got)
	}
}

func TestShouldRejectInvalidMailHosts(t *testing.T) {
	t.Parallel()
	text := email + "address: a@bad_host\n    smtp_url: smtp://host:0"

	_, err := config.Parse(text, fileName, home)

	wantProblems(t, err, config.Problem{Location: "notify.email.address", Kind: config.NotAddress}, config.Problem{Location: "notify.email.smtp_url", Kind: config.NotSMTPURL})
}
