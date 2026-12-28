package displaytexttests

import (
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	displaytext "github.com/dahl-jar/jobranger/cli/internal/display-text"
)

func TestShouldFormatConfigProblems(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name               string
		kind               config.Kind
		english, norwegian string
	}{
		{"should report an unknown setting", config.UnknownKey, "config.yaml: is not a known setting", "config.yaml: er ikke en kjent innstilling"},
		{"should report a missing required setting", config.Required, "config.yaml: is required", "config.yaml: må fylles ut"},
		{"should report an invalid boolean", config.NotBoolean, "config.yaml: is not true or false", "config.yaml: er ikke true eller false"},
		{"should report an invalid number", config.NotNumber, "config.yaml: is not a number", "config.yaml: er ikke et tall"},
		{"should report non-text input", config.NotText, "config.yaml: is not text", "config.yaml: er ikke tekst"},
		{"should report a malformed list", config.NotList, "config.yaml: is not a list", "config.yaml: er ikke en liste"},
		{"should report a malformed settings section", config.NotSection, "config.yaml: is not a section of settings", "config.yaml: er ikke en gruppe med innstillinger"},
		{"should report allowed choices in order", config.NotChoice, "config.yaml: is not one of: nb, en", "config.yaml: er ikke en av: nb, en"},
		{"should report an amount outside the limits", config.AmountOutOfRange, "config.yaml: is not between 0 and 1000000", "config.yaml: er ikke mellom 0 og 1000000"},
		{"should report an invalid time format", config.RunTimeFormat, "config.yaml: is not a time in HH:MM form", "config.yaml: er ikke et klokkeslett på formen TT:MM"},
		{"should report run times too close together", config.RunTimesTooClose, "config.yaml: are less than 2 hours apart", "config.yaml: ligger mindre enn 2 timer fra hverandre"},
		{"should report an invalid Ollama URL", config.NotOllamaURL, "config.yaml: is not an http or https URL with a host", "config.yaml: er ikke en http- eller https-adresse med vertsnavn"},
		{"should report an invalid SMTP URL", config.NotSMTPURL, "config.yaml: is not smtp://host[:port] or smtps://host[:port] without a user, path or query", "config.yaml: er ikke smtp://vert[:port] eller smtps://vert[:port] uten bruker, sti eller spørring"},
		{"should report an invalid email address", config.NotAddress, "config.yaml: is not one email address", "config.yaml: er ikke én e-postadresse"},
		{"should report an invalid sender address", config.NotSender, "config.yaml: is not one sender address", "config.yaml: er ikke én avsenderadresse"},
		{"should report a missing email address", config.AddressMissing, "config.yaml: email is on but no email address is set", "config.yaml: e-post er slått på, men ingen e-postadresse er satt"},
		{"should report a missing SMTP server", config.SMTPURLMissing, "config.yaml: email goes through SMTP but no SMTP server (smtp_url) is set", "config.yaml: e-post går via SMTP, men ingen SMTP-server (smtp_url) er satt"},
		{"should report a forbidden alias", config.AliasUsed, "config.yaml: uses an alias (*name), which the config file does not allow", "config.yaml: bruker et alias (*navn), som ikke er tillatt i oppsettsfilen"},
		{"should report a duplicate key", config.DuplicateKey, "config.yaml: appears more than once", "config.yaml: står mer enn én gang"},
		{"should report the invalid YAML line", config.NotYAML, "config.yaml: is not valid YAML (line 7)", "config.yaml: er ikke gyldig YAML (linje 7)"},
		{"should report invalid UTF-8", config.NotUTF8, "config.yaml: is not UTF-8 text", "config.yaml: er ikke UTF-8-tekst"},
		{"should report an unreadable file", config.Unreadable, "config.yaml: could not be read", "config.yaml: kunne ikke leses"},
	}
	for _, tc := range cases {
		for language, want := range map[displaytext.Language]string{"en": tc.english, "nb": tc.norwegian} {
			t.Run(tc.name+" in "+string(language), func(t *testing.T) {
				t.Parallel()
				problem := config.Problem{Location: "config.yaml", Kind: tc.kind, Line: 7, Allowed: []string{"nb", "en"}}
				texts := displaytext.SettingsFor(language)

				got := texts.Problem(problem)

				if got != want {
					t.Errorf("%s message = %q, want %q", language, got, want)
				}
			})
		}
	}
}
