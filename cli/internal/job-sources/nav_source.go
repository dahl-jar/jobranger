package jobsources

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
	searchwords "github.com/dahl-jar/jobranger/cli/internal/search-words"
	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	navOrigin                              = "https://pam-stilling-feed.nav.no"
	navPrefix                              = NAV + ":"
	navDateLength                          = 10
	navAuthorizationFormat invalidResponse = "no JWT in publicToken response"
	navEntryJSON           invalidResponse = "invalid nav entry JSON"
	navEntryType           invalidResponse = "nav entry is not an object"
)

var navToken = regexp.MustCompile("eyJ[A-Za-z0-9_.-]+")

type navSource struct{}

func (navSource) Name() string { return NAV }

type navRun struct {
	input  Input
	header http.Header
	batch  Batch
	failed failedAds
}

func (navSource) Fetch(ctx context.Context, input Input) (Batch, error) {
	empty := Batch{Source: NAV}
	header, err := navHeaders(ctx, input.Client)
	select {
	case <-ctx.Done():
		return Batch{Source: NAV, Partial: true}, nil
	default:
	}
	if err != nil {
		input.Log.NavTokenFailed(sourceFailure(err))
		return empty, &FailedError{Reason: "nav token failed", Cause: err}
	}
	run := navRun{input: input, header: header, batch: Batch{
		Source:  NAV,
		Places:  make(map[string]string),
		SeenIDs: make(map[string]bool),
		Active:  make(map[string]bool),
	}}
	changes, err := run.scan(ctx)
	select {
	case <-ctx.Done():
		return Batch{Source: NAV, Partial: true}, nil
	default:
	}
	if err != nil {
		input.Log.NavFeedFailed(sourceFailure(err))
		return empty, &FailedError{Reason: "nav feed failed", Cause: err, Batch: &empty}
	}
	run.failed = loadFailedAds(input, NAV)
	run.open(ctx, changes)
	if err := run.failed.save(NAV, run.batch.Places); err != nil {
		run.batch.Places = nil
		return run.batch, &FailedError{Reason: "nav failures not saved", Cause: err, Batch: &run.batch}
	}
	return run.batch, nil
}

func navHeaders(ctx context.Context, client *webrequests.Client) (http.Header, error) {
	body, err := client.Page(ctx, webrequests.Request{URL: navOrigin + "/api/publicToken"})
	if err != nil {
		return nil, err
	}
	token := navToken.FindString(pagetext.ValidText(body))
	if token == "" {
		return nil, navAuthorizationFormat
	}
	return http.Header{"Authorization": {"Bearer " + token}}, nil
}

func (run *navRun) queue(changes []navChange) []string {
	var ids []string
	wanted := make(map[string]bool)
	for _, change := range changes {
		run.batch.SeenIDs[change.ID] = true
		run.batch.Active[change.ID] = change.Active
		if !change.Active {
			run.failed.remove(change.ID)
		} else if change.Wanted || run.input.KnownIDs[change.ID] {
			wanted[change.ID] = true
			ids = append(ids, change.ID)
		}
	}
	for _, adID := range slices.Sorted(maps.Keys(run.failed)) {
		if !wanted[adID] {
			ids = append(ids, adID)
		}
	}
	return ids
}

func (run *navRun) open(ctx context.Context, changes []navChange) {
	ids := run.queue(changes)
	for i, adID := range ids {
		err := run.detail(ctx, adID)
		if ctx.Err() != nil {
			run.batch.Partial = true
			for _, pending := range ids[i:] {
				if _, exists := run.failed[pending]; !exists {
					run.failed[pending] = failedAd{Since: run.input.RunStarted.UTC()}
				}
			}
			return
		}
		if err != nil {
			run.input.Log.NavEntryFailed(adID, sourceFailure(err))
			run.failed.add(run.input, NAV, adID, failedAd{}, err)
			continue
		}
		run.failed.remove(adID)
	}
}

func (run *navRun) detail(ctx context.Context, id string) error {
	uuid := strings.TrimPrefix(id, navPrefix)
	address := navOrigin + "/api/v1/feedentry/" + url.PathEscape(uuid)
	body, err := run.input.Client.Page(ctx, webrequests.Request{URL: address, Header: run.header})
	if err != nil {
		return err
	}
	document, ok := jsonvalues.ReadDocument(body)
	if !ok {
		return navEntryJSON
	}
	fields, ok := jsonvalues.ReadFields(document)
	if !ok {
		return navEntryType
	}
	if status, _ := fields.Text("status"); status == "INACTIVE" {
		run.batch.Active[id] = false
		return nil
	}
	content, ok := fields.Fields("ad_content")
	if !ok {
		return nil
	}
	if run.input.KnownIDs[id] {
		run.batch.Updated = append(run.batch.Updated, navAd(id, content))
	} else if navDeveloper(content, run.input.Plan) {
		run.batch.Ads = append(run.batch.Ads, navAd(id, content))
	}
	return nil
}

func navDeveloper(content jsonvalues.Fields, plan searchwords.Plan) bool {
	for _, category := range content.Items("occupationCategories") {
		level1, _ := category.Text("level1")
		level2, _ := category.Text("level2")
		if plan.IsDeveloperCategory(level1, level2) {
			return true
		}
	}
	for _, category := range content.Items("categoryList") {
		kind, _ := category.Text("categoryType")
		code, ok := category.Text("code")
		if kind != "STYRK08" || !ok {
			continue
		}
		for _, prefix := range plan.NAVOccupations {
			if strings.HasPrefix(code, prefix) {
				return true
			}
		}
	}
	title, _ := content.Text("title")
	jobTitle, _ := content.Text("jobtitle")
	return plan.TitleMatches(title) || plan.TitleMatches(jobTitle)
}

func navAd(id string, content jsonvalues.Fields) ads.Ad {
	ad := ads.Ad{ID: id, Source: NAV, SourceID: strings.TrimPrefix(id, navPrefix), Location: navLocation(content.Items("workLocations"))}
	ad.Title, _ = content.Text("title")
	employer, _ := content.Fields("employer")
	ad.Company, _ = employer.Text("name")
	ad.URL, _ = content.FilledText("link")
	if ad.URL == "" {
		ad.URL, _ = content.Text("sourceurl")
	}
	if link, ok := content.FilledText("applicationUrl"); ok {
		ad.ApplyURL = &link
	}
	if published, ok := content.FilledText("published"); ok {
		ad.Published = savedDate(published)
	}
	if expires, ok := content.FilledText("expires"); ok && unicodetext.Length(expires) >= navDateLength {
		ad.Deadline = new(unicodetext.Head(expires, navDateLength))
	}
	markup, _ := content.Text("description")
	if description := pagetext.PlainText(markup); description != "" {
		ad.Description = &description
	}
	return ad
}

func navLocation(places []jsonvalues.Fields) string {
	seen := make(map[string]bool)
	var names []string
	for _, place := range places {
		for _, key := range []string{"city", "municipal"} {
			text, _ := place.Text(key)
			name := strings.TrimSpace(text)
			lower := strings.ToLower(name)
			if name != "" && !seen[lower] {
				names = append(names, name)
				seen[lower] = true
			}
		}
	}
	return strings.Join(names, ", ")
}
