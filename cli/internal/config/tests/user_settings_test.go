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
		config.Problem{Location: "targets.limits.levels.1", Kind: config.NotChoice, Allowed: []string{"junior", "mid", "senior", "lead", "none"}},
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
		{"should escape percent before version", "https://host/%/v1", "https://host/%25"},
		{"should escape nonhex digits", "https://host/%zz", "https://host/%25zz"},
		{"should keep complete escapes", "https://host/%2F%2", "https://host/%2F%252"},
		{"should escape fragment", "http://host/#%", "http://host#%25"},
		{"should escape space in login", "http://u:a b@host", "http://u:a%20b@host"},
		{"should escape caret in login", "http://u:a^b@host", "http://u:a%5Eb@host"},
		{"should escape brace in login", "http://u:a{b@host", "http://u:a%7Bb@host"},
		{"should escape closing brace in login", "http://u:a}b@host", "http://u:a%7Db@host"},
		{"should escape double quote in login", "http://u:a\"b@host", "http://u:a%22b@host"},
		{"should escape less-than sign in login", "http://u:a<b@host", "http://u:a%3Cb@host"},
		{"should escape greater-than sign in login", "http://u:a>b@host", "http://u:a%3Eb@host"},
		{"should escape opening bracket in login", "http://u:a[b@host", "http://u:a%5Bb@host"},
		{"should escape closing bracket in login", "http://u:a]b@host", "http://u:a%5Db@host"},
		{"should escape backtick in login", "http://u:a`b@host", "http://u:a%60b@host"},
		{"should escape pipe in login", "http://u:a|b@host", "http://u:a%7Cb@host"},
		{"should escape non-ASCII letter in login", "http://u:aæb@host", "http://u:a%C3%A6b@host"},
		{"should escape username", "http://u%:p@host", "http://u%25:p@host"},
		{"should keep one trailing dot", "http://a.b.", "http://a.b."},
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

func TestShouldRejectInvalidOllamaHost(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, url string }{
		{"should reject at sign in path after port", "http://user:12/sEcReT@127.0.0.1:11434"},
		{"should reject at sign in fragment after port", "http://user:12#sEcReT@127.0.0.1:11434"},
		{"should reject at sign in query after port", "http://user:12?sEcReT@127.0.0.1:11434"},
		{"should reject at sign in path after empty port", "http://user:/sEcReT@127.0.0.1:11434"},
		{"should reject at sign in path after host", "http://tok/sEcReT@127.0.0.1:11434"},
		{"should reject oversized port", "http://localhost:99999"},
		{"should reject leading dot", "http://.a"},
		{"should reject empty inner label", "http://user@a..b"},
		{"should reject two trailing dots", "http://a.."},
		{"should reject leading halfwidth dot", "http://\uff61a"},
		{"should reject adjacent fullwidth dots", "http://a\uff0e\uff0eb"},
		{"should reject mixed trailing dots", "http://a.\u3002"},
		{"should reject percent in hostname", "http://ho%st"},
		{"should reject lone dot", "http://."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := ollama + tc.url

			_, err := config.Parse(text, fileName, home)

			wantProblems(t, err, config.Problem{Location: "model.ollama_url", Kind: config.NotOllamaURL})
			if strings.Contains(err.Error(), "sEcReT") {
				t.Error("settings error exposed Ollama login")
			}
		})
	}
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
	for _, tc := range []struct{ name, address, smtp string }{
		{"should accept international letters", "a@blå.no", "smtps://[::1]:465/"},
		{"should preserve international label separators", "a@ü\u3002no", "smtp://é\u3002no"},
		{"should preserve wide dots between ASCII labels", "a@ab\u3002no", "smtp://ab\u3002no"},
		{"should allow inner hyphens", "a@ab--cd.test", "smtp://12--34.test"},
		{"should keep ASCII labels literal", "a@xn--a.test", "SMTP://ab--cd.test"},
		{"should map international labels with hyphens", "a@ß--x.test", "smtp://bé--x.test"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := email + "address: " + tc.address + "\n    smtp_url: " + tc.smtp

			settings := parse(t, text)

			got := settings.Notify.Email
			if got.Address == nil || *got.Address != tc.address || got.SMTPURL == nil || *got.SMTPURL != tc.smtp {
				t.Errorf("unexpected mail settings %+v", got)
			}
		})
	}
}

func TestShouldRejectInvalidMailHosts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, address, smtp string }{
		{"should report both invalid mail settings", "a@bad_host", "smtp://host:0"},
		{"should reject long s in smtp scheme", "a@bad_host", "ſmtp://host"},
		{"should reject outer hyphens", "a@ab--.test", "smtp://-ab.test"},
		{"should reject hyphens beside wide dots", "a@bücher-\u3002no", "smtp://blå\u3002-é.no"},
		{"should reject empty labels", "a@a..test", "smtp://a..test"},
		{"should reject oversized labels", "a@" + strings.Repeat("a", 64), "smtp://" + strings.Repeat("abc.", 63) + "ab"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := email + "address: " + tc.address + "\n    smtp_url: " + tc.smtp

			_, err := config.Parse(text, fileName, home)

			wantProblems(t, err, config.Problem{Location: "notify.email.address", Kind: config.NotAddress}, config.Problem{Location: "notify.email.smtp_url", Kind: config.NotSMTPURL})
		})
	}
}
