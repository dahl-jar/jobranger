package jobsources

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

type Input struct {
	Client     *webrequests.Client
	Plan       searchwords.Plan
	RunStarted time.Time
	KnownIDs   map[string]bool
	Places     map[string]string
	Pending    []ads.Ad
	Log        *logs.Writer
}

type Batch struct {
	Source       string
	Ads, Updated []ads.Ad
	SeenIDs      map[string]bool
	Places       map[string]string
	Active       map[string]bool
	ListedIDs    *[]string
	Finn         *FinnLists
	Pages        []AdPage
	Partial      bool
	JobTitles    map[string]string
}

type FinnLists struct {
	CategoryIDs, RecentIDs, UnlistedIDs []string
	WindowStart                         *time.Time
	Complete                            bool
}

type AdPage struct {
	AdID                         string
	Description, ApplyURL, Label *string
}

type Outcome struct {
	Source    string
	Batch     *Batch
	Err       error
	Cancelled bool
}

func Read(ctx context.Context, source Source, input Input) (outcome Outcome) {
	outcome.Source = "unknown"
	defer func() {
		if recover() != nil {
			outcome = Outcome{Source: outcome.Source, Err: &FailedError{Reason: "source crashed"}}
			input.Log.SourceCrashed(outcome.Source, logs.SourceFailure{Code: logs.SourcePanic})
		}
	}()

	outcome.Source = source.Name()
	batch, err := source.Fetch(ctx, input)
	if err == nil {
		outcome.Batch = &batch
		outcome.Cancelled = batch.Partial
		return outcome
	}
	if failure, ok := errors.AsType[*FailedError](err); ok {
		outcome.Batch = failure.Batch
	} else if stopped := ctx.Err(); stopped != nil && errors.Is(err, stopped) {
		outcome.Cancelled = true
		return outcome
	}
	outcome.Err = err
	input.Log.SourceFailed(outcome.Source, sourceFailure(err))
	return outcome
}

func escapeParameter(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}
