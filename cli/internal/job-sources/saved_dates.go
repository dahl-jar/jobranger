package jobsources

import (
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func savedDate(text string) *string {
	if moment, err := time.Parse(time.RFC3339, text); err == nil {
		formatted := database.FormatTime(moment)
		return &formatted
	}

	if day, err := time.Parse(time.DateOnly, text); err == nil {
		formatted := database.FormatDate(day)
		return &formatted
	}

	return nil
}
