package jobsources

import (
	"context"

	"github.com/dahl-jar/jobranger/cli/internal/config"
)

const (
	Finn     = "finn"
	NAV      = "nav"
	LinkedIn = "linkedin"
)

type Source interface {
	Name() string
	Fetch(ctx context.Context, input Input) (Batch, error)
}

func Enabled(sources config.Sources) []Source {
	var enabled []Source
	if sources.Finn {
		enabled = append(enabled, finnSource{})
	}
	if sources.Nav {
		enabled = append(enabled, navSource{})
	}
	if sources.LinkedIn {
		enabled = append(enabled, linkedInSource{})
	}
	if sources.Employers {
		for _, feed := range sources.EmployerFeeds {
			if feed.Kind == "ashby" {
				enabled = append(enabled, ashbySource{feed: feed})
			} else {
				enabled = append(enabled, teamtailorSource{feed: feed})
			}
		}
	}
	return enabled
}

func IsImported(source string) bool {
	return source == Finn || source == NAV
}
