package jobsources

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"time"

	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	navFeed                      = navOrigin + "/api/v1/feed"
	navWindow                    = 30 * 24 * time.Hour
	navPageLimit                 = 200
	navRepeated  invalidResponse = "nav feed page repeats"
	navBadLink   invalidResponse = "nav feed link leaves the API host"
	navLinkType  invalidResponse = "nav feed link is not text"
	navPageJSON  invalidResponse = "invalid nav feed JSON"
	navPageType  invalidResponse = "nav feed page is not an object"
	navItemsType invalidResponse = "nav feed items is not a list"
)

var navUUID = regexp.MustCompile("(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$")

type navChange struct {
	ID             string
	Active, Wanted bool
}

type navPage struct {
	URL, Next, Marker string
	Changes           []navChange
	Skipped           int
}

func (run *navRun) scan(ctx context.Context) ([]navChange, error) {
	address, marker, first := run.startPage()
	visited := make(map[string]bool)
	var changes []navChange
	for count := 0; address != "" && count < navPageLimit; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if visited[address] {
			return nil, navRepeated
		}
		visited[address] = true
		body, err := run.loadPage(ctx, address)
		if err != nil {
			if shouldRestartNAV(count, first, err) {
				address, marker, first = navFeed, "", true
				continue
			}
			return nil, err
		}
		page, err := run.readNAVPage(ctx, body, address, marker, first)
		if err != nil {
			return nil, err
		}
		if page.Skipped > 0 {
			run.input.Log.NavItemsSkipped(page.Skipped)
		}
		changes = append(changes, page.Changes...)
		address, marker = page.Next, page.Marker
		run.batch.Places[navPageKey], run.batch.Places[navBoundaryKey] = page.URL, marker
		count++
	}
	return navFinalChanges(changes), nil
}

func navFinalChanges(changes []navChange) []navChange {
	last := make(map[string]int)
	for i, change := range changes {
		last[change.ID] = i
	}
	final := changes[:0]
	for i, change := range changes {
		if last[change.ID] == i {
			final = append(final, change)
		}
	}
	return final
}

func navAddress(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	reference, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	origin, err := url.Parse(navOrigin)
	if err != nil {
		return "", false
	}
	address := origin.ResolveReference(reference)
	return address.String(), webrequests.SameOrigin(origin, address)
}

func navLink(fields jsonvalues.Fields, key string) (string, error) {
	value, exists := fields[key]
	if !exists || value.Kind() == 'n' {
		return "", nil
	}
	text, ok := jsonvalues.ReadString(value)
	if !ok {
		return "", navLinkType
	}
	if text == "" {
		return "", nil
	}
	address, ok := navAddress(text)
	if !ok {
		return "", navBadLink
	}
	return address, nil
}

func (run *navRun) readNAVPage(ctx context.Context, body []byte, request, marker string, first bool) (navPage, error) {
	document, ok := jsonvalues.ReadDocument(body)
	if !ok {
		return navPage{}, navPageJSON
	}
	fields, ok := jsonvalues.ReadFields(document)
	if !ok {
		return navPage{}, navPageType
	}
	address, err := navLink(fields, "feed_url")
	if err != nil {
		return navPage{}, err
	}
	next, err := navLink(fields, "next_url")
	if err != nil {
		return navPage{}, err
	}
	page := navPage{URL: cmp.Or(address, request), Next: next}
	value, exists := fields["items"]
	if !exists {
		return page, nil
	}
	items, ok := jsonvalues.ReadItems(value)
	if !ok {
		return navPage{}, navItemsType
	}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return navPage{}, err
		}
		outer, _ := jsonvalues.ReadFields(item)
		page.addEntry(outer, marker, first, run.input.Plan)
	}
	return page, nil
}

func shouldRestartNAV(count int, first bool, err error) bool {
	status, ok := errors.AsType[*webrequests.StatusError](err)
	return count == 0 && !first && ok && status.Status == http.StatusNotFound
}

func (run *navRun) loadPage(ctx context.Context, address string) ([]byte, error) {
	header := run.header.Clone()
	if address == navFeed {
		header.Set("If-Modified-Since", run.input.RunStarted.UTC().Add(-navWindow).Format(http.TimeFormat))
	}
	return run.input.Client.Page(ctx, webrequests.Request{URL: address, Header: header})
}

func (page *navPage) addEntry(outer jsonvalues.Fields, marker string, first bool, plan searchwords.Plan) {
	entry, _ := outer.Fields("_feed_entry")
	uuid, _ := entry.Text("uuid")
	page.Marker = ""
	if !navUUID.MatchString(uuid) {
		page.Skipped++
		return
	}
	if edited, ok := entry.FilledText("sistEndret"); ok {
		page.Marker = uuid + " " + edited
	}
	if marker != "" && page.Marker == marker {
		page.Changes = nil
		return
	}
	status, _ := entry.Text("status")
	active := status == "ACTIVE"
	wanted := active
	if first && active {
		title, ok := entry.FilledText("title")
		if !ok {
			title, _ = outer.Text("title")
		}
		wanted = plan.TitleMatches(title)
	}
	page.Changes = append(page.Changes, navChange{ID: navPrefix + uuid, Active: active, Wanted: wanted})
}

func (run *navRun) startPage() (string, string, bool) {
	address, ok := navAddress(run.input.Places[navPageKey])
	if !ok || address == navFeed {
		return navFeed, "", true
	}
	return address, run.input.Places[navBoundaryKey], false
}
