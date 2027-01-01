package displaytext

import (
	"strconv"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

type Settings struct {
	Missing, Access string
	language        Language
}

func SettingsFor(language Language) Settings {
	if language == norwegian {
		return Settings{
			Missing:  "Ingen oppsettsfil ennå. Sett opp med: jobranger init",
			Access:   "Kan ikke lese en jobranger-fil. Sjekk tilgangene til mappen.",
			language: language,
		}
	}
	return Settings{
		Missing:  "No config yet. Set up with: jobranger init",
		Access:   "Cannot read a jobranger file. Check the folder permissions.",
		language: language,
	}
}

var reasons = [...]struct{ english, norwegian string }{
	config.UnknownKey:       {"is not a known setting", "er ikke en kjent innstilling"},
	config.Required:         {"is required", "må fylles ut"},
	config.NotBoolean:       {"is not true or false", "er ikke true eller false"},
	config.NotNumber:        {"is not a number", "er ikke et tall"},
	config.NotText:          {"is not text", "er ikke tekst"},
	config.NotList:          {"is not a list", "er ikke en liste"},
	config.NotSection:       {"is not a section of settings", "er ikke en gruppe med innstillinger"},
	config.AmountOutOfRange: {"is not between 0 and 1000000", "er ikke mellom 0 og 1000000"},
	config.RunTimeFormat:    {"is not a time in HH:MM form", "er ikke et klokkeslett på formen TT:MM"},
	config.RunTimesTooClose: {"are less than 2 hours apart", "ligger mindre enn 2 timer fra hverandre"},
	config.NotOllamaURL:     {"is not an http or https URL with a host", "er ikke en http- eller https-adresse med vertsnavn"},
	config.NotSMTPURL:       {"is not smtp://host[:port] or smtps://host[:port] without a user, path or query", "er ikke smtp://vert[:port] eller smtps://vert[:port] uten bruker, sti eller spørring"},
	config.NotAddress:       {"is not one email address", "er ikke én e-postadresse"},
	config.NotSender:        {"is not one sender address", "er ikke én avsenderadresse"},
	config.AddressMissing:   {"email is on but no email address is set", "e-post er slått på, men ingen e-postadresse er satt"},
	config.SMTPURLMissing:   {"email goes through SMTP but no SMTP server (smtp_url) is set", "e-post går via SMTP, men ingen SMTP-server (smtp_url) er satt"},
	config.AliasUsed:        {"uses an alias (*name), which the config file does not allow", "bruker et alias (*navn), som ikke er tillatt i oppsettsfilen"},
	config.DuplicateKey:     {"appears more than once", "står mer enn én gang"},
	config.PictureSign:      {"has an emoji or picture sign, write text only", "har en emoji eller et bildetegn, skriv bare tekst"},
	config.NotUTF8:          {"is not UTF-8 text", "er ikke UTF-8-tekst"},
	config.Unreadable:       {"could not be read", "kunne ikke leses"},
	config.NotEvidenceID:    {"is not an id of 2 to 40 lowercase letters, digits or _ that starts with a letter", "er ikke en id på 2 til 40 små bokstaver, sifre eller _ som starter med en bokstav"},
	config.NotMonth:         {"is not a month in YYYY-MM form", "er ikke en måned på formen ÅÅÅÅ-MM"},
	config.BelowZero:        {"is below 0", "er under 0"},
	config.NotDocID:         {"is not a document id: doc_ and then 1 to 36 lowercase letters, digits or _", "er ikke en dokument-id: doc_ og så 1 til 36 små bokstaver, sifre eller _"},
	config.ReservedID:       {"is reserved for context ids: about_me and doc_ ids", "er reservert for kontekst-id-er: about_me og doc_-id-er"},
	config.NotDate:          {"is not a date in YYYY-MM-DD form", "er ikke en dato på formen ÅÅÅÅ-MM-DD"},
}

func (texts Settings) Problem(problem config.Problem) string {
	message := func(englishReason, norwegianReason string) string {
		if texts.language == norwegian {
			return problem.Location + ": " + norwegianReason
		}
		return problem.Location + ": " + englishReason
	}

	switch problem.Kind {
	case config.UnknownKey,
		config.Required,
		config.NotBoolean,
		config.NotNumber,
		config.NotText,
		config.NotList,
		config.NotSection,
		config.AmountOutOfRange,
		config.RunTimeFormat,
		config.RunTimesTooClose,
		config.NotOllamaURL,
		config.NotSMTPURL,
		config.NotAddress,
		config.NotSender,
		config.AddressMissing,
		config.SMTPURLMissing,
		config.DuplicateKey,
		config.NotUTF8,
		config.NotEvidenceID,
		config.NotMonth,
		config.BelowZero,
		config.NotDocID,
		config.ReservedID,
		config.NotDate,
		config.Unreadable:
		reason := reasons[problem.Kind]
		return message(reason.english, reason.norwegian)
	case config.AliasUsed, config.PictureSign:
		reason := reasons[problem.Kind]
		if problem.Line == 0 {
			return message(reason.english, reason.norwegian)
		}
		return message(reason.english+" (line ", reason.norwegian+" (linje ") + strconv.Itoa(problem.Line) + ")"
	case config.TooLong:
		return message("is longer than "+problem.Limit+" characters", "er lengre enn "+problem.Limit+" tegn")
	case config.TooMany:
		return message("has more than "+problem.Limit+" entries", "har mer enn "+problem.Limit+" oppføringer")
	case config.NotChoice:
		return message("is not one of: ", "er ikke en av: ") + strings.Join(problem.Allowed, ", ")
	case config.NotYAML:
		return message("is not valid YAML (line ", "er ikke gyldig YAML (linje ") + strconv.Itoa(problem.Line) + ")"
	}
	return texts.Access
}
