package displaytext

type Arguments struct{ Unknown, Option, Invalid, Hint, Unavailable string }

func ArgumentsFor(language Language) Arguments {
	if language == norwegian {
		return Arguments{
			Unknown:     "Ukjent kommando eller argument '%s'.",
			Option:      "Ugyldig bruk av '%s'.",
			Invalid:     "Argumentene er ikke gyldige.",
			Hint:        "Kjør 'jobranger --help' for bruk.",
			Unavailable: "Go-versjonen av jobranger støtter ikke denne kommandoen ennå.",
		}
	}
	return Arguments{
		Unknown:     "Unknown command or argument '%s'.",
		Option:      "Invalid use of '%s'.",
		Invalid:     "The arguments are not valid.",
		Hint:        "Run 'jobranger --help' for usage.",
		Unavailable: "The Go CLI does not support this command yet.",
	}
}
