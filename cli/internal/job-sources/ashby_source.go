package jobsources

import (
	"context"
	"encoding/json/jsontext"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

const (
	ashbyBoard                       = "https://api.ashbyhq.com/posting-api/job-board/"
	ashbyMalformed   invalidResponse = "ashby returned malformed JSON"
	ashbyMissingJobs invalidResponse = "ashby payload has no jobs list"
)

type ashbySource struct{ feed config.Feed }

func (source ashbySource) Name() string { return source.feed.Kind + ":" + source.feed.Key }

func (source ashbySource) Fetch(ctx context.Context, input Input) (Batch, error) {
	address := ashbyBoard + escapeParameter(source.feed.Board)
	body, err := input.Client.Page(ctx, webrequests.Request{URL: address})
	if err != nil || ctx.Err() != nil {
		return feedFailure(ctx, source.Name(), err)
	}
	document, ok := jsonvalues.ReadDocument(body)
	if !ok {
		return feedFailure(ctx, source.Name(), ashbyMalformed)
	}
	root, ok := jsonvalues.ReadFields(document)
	if !ok {
		return feedFailure(ctx, source.Name(), ashbyMissingJobs)
	}
	jobs, ok := jsonvalues.ReadItems(root["jobs"])
	if !ok {
		return feedFailure(ctx, source.Name(), ashbyMissingJobs)
	}
	var listings []ads.Ad
	var skipped int
	for _, raw := range jobs {
		listing, bad := source.job(raw)
		if bad {
			skipped++
		}
		if listing.ID != "" {
			listings = append(listings, listing)
		}
	}
	if skipped > 0 {
		input.Log.AshbyJobsSkipped(source.Name(), skipped)
	}
	return employerBatch(ctx, source.Name(), listings)
}

func (source ashbySource) job(raw jsontext.Value) (ad ads.Ad, bad bool) {
	job, ok := jsonvalues.ReadFields(raw)
	if !ok {
		return ads.Ad{}, true
	}
	identifier, _ := job.Text("id")
	title, _ := job.Text("title")
	address, _ := job.Text("jobUrl")
	identifier, title, address = strings.TrimSpace(identifier), strings.TrimSpace(title), strings.TrimSpace(address)
	listed := job["isListed"].Kind()
	if identifier == "" || title == "" || address == "" || (listed != 't' && listed != 'f') {
		return ads.Ad{}, true
	}
	if listed == 'f' {
		return ads.Ad{}, false
	}
	places := ashbyPlaces(job)
	if len(places) == 0 {
		return ads.Ad{}, false
	}
	description, _ := job.Text("descriptionHtml")
	published, _ := job.Text("publishedAt")
	name := source.Name()
	return ads.Ad{
		ID: name + ":" + identifier, Source: name, SourceID: identifier,
		Title: title, URL: address, Company: source.feed.Company, Location: feedPlaces(places),
		Description: new(pagetext.PlainText(description)), Published: savedDate(published),
	}, false
}

func ashbyPlaces(job jsonvalues.Fields) []string {
	primary, city := ashbyPlace(job)
	var cities []string
	var fallback string
	if inNorway(primary) {
		fallback = primary
		if city != "" {
			cities = append(cities, city)
		}
	}
	for _, entry := range job.Items("secondaryLocations") {
		country, locality := ashbyPlace(entry)
		if !inNorway(country) {
			continue
		}
		if fallback == "" {
			fallback = country
		}
		if locality != "" {
			cities = append(cities, locality)
		}
	}
	if len(cities) > 0 {
		return cities
	}
	return ashbyFallback(job, primary, fallback)
}

func ashbyPlace(entry jsonvalues.Fields) (country, city string) {
	address, _ := entry.Fields("address")
	postal, nested := address.Fields("postalAddress")
	if !nested {
		postal = address
	}
	country, _ = postal.Text("addressCountry")
	if country = strings.TrimSpace(country); country != "" {
		city, _ = postal.Text("addressLocality")
		return country, strings.TrimSpace(city)
	}
	location, _ := entry.Text("location")
	lastComma := strings.LastIndex(location, ",")
	if lastComma < 0 {
		return strings.TrimSpace(location), ""
	}
	city, _, _ = strings.Cut(location, ",")
	return strings.TrimSpace(location[lastComma+1:]), strings.TrimSpace(city)
}

func ashbyFallback(job jsonvalues.Fields, primary, fallback string) []string {
	if inNorway(primary) {
		location, _ := job.Text("location")
		if label := strings.TrimSpace(location); label != "" {
			return []string{label}
		}
	}
	if fallback != "" {
		return []string{fallback}
	}
	return nil
}
