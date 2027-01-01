package jobsources

import (
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

const (
	finnSince         = "finn_recent_since"
	linkedInWindowKey = "linkedin_since"
	navPageKey        = "nav_position"
	navBoundaryKey    = "nav_marker"
)

const (
	firstWindow = 7 * 24 * time.Hour
	overlap     = 24 * time.Hour
)

func startTime(input Input, key string) time.Time {
	since, err := time.Parse(time.RFC3339, input.Places[key])
	if err != nil {
		return input.RunStarted.Add(-firstWindow)
	}

	return since
}

func advancedTime(started time.Time) string {
	return database.FormatTime(started.Add(-overlap))
}
