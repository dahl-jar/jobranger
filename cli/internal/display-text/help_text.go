package displaytext

type Help struct {
	Description, Usage, Arguments, Options, Commands, Command, Choices, HelpOption, VersionOption, ID string
	Descriptions                                                                                      map[string]string
}

func HelpFor(language Language) Help {
	if language == norwegian {
		return Help{
			Description:   "Beskrivelse:",
			Usage:         "Bruk:",
			Arguments:     "Argumenter:",
			Options:       "Valg:",
			Commands:      "Kommandoer:",
			Command:       "kommando",
			Choices:       "valg",
			HelpOption:    "Vis hjelp og bruk",
			VersionOption: "Vis versjonen",
			ID:            "Nettleserens id, eller starten av den.",
			Descriptions: map[string]string{
				"":               "Finner stillingsannonser på FINN, NAV, LinkedIn og arbeidsgiveres jobbsider som passer profilen din.",
				"pair":           "Koble nettsiden til denne maskinen.",
				"init":           "Sett opp jobranger: modell, profil, grenser og levering.",
				"run":            "Les jobbkildene, sjekk nye annonser og send resultatene.",
				"devices":        "Vis eller fjern tilkoblede nettlesere.",
				"devices list":   "Vis tilkoblede nettlesere.",
				"devices revoke": "Fjern én tilkoblet nettleser.",
				"unpair":         "Fjern alle tilkoblede nettlesere.",
				"report":         "Vis de åpne treffene dine.",
				"logs":           "Vis logglinjene fra siste kjøring.",
				"config":         "Vis eller endre oppsettsfilen.",
				"config show":    "Skriv ut oppsettsfilen.",
				"config edit":    "Åpne oppsettsfilen i redigeringsprogrammet.",
				"guidance":       "Vis, endre eller tilbakestill instruksene for vurderingen.",
				"guidance show":  "Skriv ut instruksene for vurderingen.",
				"guidance edit":  "Åpne instruksene for vurderingen i redigeringsprogrammet.",
				"guidance reset": "Gå tilbake til standardinstruksene.",
				"about":          "Endre teksten om deg.",
				"about edit":     "Åpne teksten om deg i redigeringsprogrammet.",
				"context":        "Vis kontekstdokumentene dine.",
				"context list":   "List opp kontekstdokumentene dine.",
			},
		}
	}
	return Help{
		Description:   "Description:",
		Usage:         "Usage:",
		Arguments:     "Arguments:",
		Options:       "Options:",
		Commands:      "Commands:",
		Command:       "command",
		Choices:       "options",
		HelpOption:    "Show help and usage",
		VersionOption: "Show the version",
		ID:            "The browser's id, or the start of it.",
		Descriptions: map[string]string{
			"":               "Finds job ads on FINN, NAV, LinkedIn and employer job boards that fit your profile.",
			"pair":           "Connect the website to this machine.",
			"init":           "Set up jobranger: model, profile, limits and delivery.",
			"run":            "Read the job sources, check new ads and send the results.",
			"devices":        "Show or remove paired browsers.",
			"devices list":   "List paired browsers.",
			"devices revoke": "Remove one paired browser.",
			"unpair":         "Remove every paired browser.",
			"report":         "Show your open matches.",
			"logs":           "Show the log lines from the last run.",
			"config":         "Show or edit the config file.",
			"config show":    "Print the config file.",
			"config edit":    "Open the config file in your editor.",
			"guidance":       "Show, edit or reset the matching guidance.",
			"guidance show":  "Print the matching guidance.",
			"guidance edit":  "Open the matching guidance in your editor.",
			"guidance reset": "Go back to the default guidance.",
			"about":          "Edit the text about you.",
			"about edit":     "Open the text about you in your editor.",
			"context":        "Show your context documents.",
			"context list":   "List your context documents.",
		},
	}
}
