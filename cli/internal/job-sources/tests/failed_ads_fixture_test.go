package jobsourcestests

import (
	"fmt"
	"maps"
	"net/http"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/config"
	jobsources "github.com/dahl-jar/jobranger/cli/internal/job-sources"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	savedUUID = "00000000-0000-4000-8000-000000000001"
)

type savedSite struct {
	places    map[string]string
	directory string
	status    int
	fresh     []string
	card      string
}

func (site *savedSite) RoundTrip(request *http.Request) (*http.Response, error) {
	return sourcePage(site.savedReply(request))
}

func (site *savedSite) savedReply(request *http.Request) (int, string) {
	address := request.URL
	switch {
	case address.Path == "/api/publicToken":
		return http.StatusOK, "x eyJ.a-b eyJ.z"
	case strings.HasPrefix(address.Path, "/api/v1/feed/") || address.Path == "/api/v1/feed":
		items := ""
		if len(site.fresh) > 0 {
			items = fmt.Sprintf(`{"_feed_entry":{"uuid":"%s","title":"Developer","status":"%s","sistEndret":"%s"}}`, savedUUID, site.fresh[0], site.fresh[1])
		}
		return http.StatusOK, `{"feed_url":"/api/v1/feed/p","items":[` + items + `]}`
	case address.Query().Has("f_TPR"):
		var cards strings.Builder
		if address.Query().Get("start") == "0" {
			for _, number := range site.fresh {
				cards.WriteString(strings.ReplaceAll(site.card, "4000000001", number))
			}
		}
		return http.StatusOK, cards.String()
	}
	return site.savedDetail(path.Base(address.Path))
}

func (site *savedSite) savedDetail(number string) (int, string) {
	if number == savedUUID {
		return site.status, `{"ad_content":{"title":"Developer"}}`
	}
	return site.status, `<div class="show-more-less-html__markup">Work</div>`
}

func (site *savedSite) savedRun(t *testing.T, source string, day, status int, fresh ...string) *jobsources.Batch {
	t.Helper()
	site.status, site.fresh = status, fresh
	if site.directory == "" {
		site.directory = t.TempDir()
		if source == "linkedin" {
			site.card, _, _ = linkedInCards(t)
		}
	}
	if site.places == nil {
		site.places = make(map[string]string)
	}
	sources := config.Sources{Nav: source == "nav", LinkedIn: source == "linkedin"}
	started := time.Date(2027, time.January, day, 0, 0, 0, 0, time.UTC)
	input := jobsources.Input{
		Client: webrequests.NewClient(site), RunStarted: started, Places: site.places,
		Plan: searchwords.Plan{LinkedInKeywords: []string{"data engineer"}}, Log: logs.New(site.directory, func() time.Time { return started }),
	}
	result := jobsources.Read(t.Context(), jobsources.Enabled(sources)[0], input)
	if result.Err != nil || result.Cancelled || result.Batch == nil {
		t.Fatalf("day %d: %+v", day, result)
	}
	maps.Copy(site.places, result.Batch.Places)
	return result.Batch
}
