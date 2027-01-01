package jobsources

import (
	"context"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/config"
	"github.com/dahl-jar/jobranger/cli/internal/database"
	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
	webrequests "github.com/dahl-jar/jobranger/cli/internal/web-requests"
)

type teamtailorSource struct{ feed config.Feed }

func (source teamtailorSource) Name() string { return source.feed.Kind + ":" + source.feed.Key }

func (source teamtailorSource) Fetch(ctx context.Context, input Input) (Batch, error) {
	body, err := input.Client.Page(ctx, webrequests.Request{URL: source.feed.Board})
	if err != nil || ctx.Err() != nil {
		return feedFailure(ctx, source.Name(), err)
	}
	channel, err := feedChannel(body)
	if err != nil {
		return feedFailure(ctx, source.Name(), err)
	}
	var listings []ads.Ad
	var skipped int
	for _, item := range channel.Nodes {
		if item.XMLName.Local != "item" {
			continue
		}
		listing, bad := source.listing(item)
		if bad {
			skipped++
		}
		if listing.ID != "" {
			listings = append(listings, listing)
		}
	}
	if skipped > 0 {
		input.Log.TeamtailorItemsSkipped(source.Name(), skipped)
	}
	return employerBatch(ctx, source.Name(), listings)
}

func (source teamtailorSource) listing(item feedNode) (ad ads.Ad, bad bool) {
	identifier := item.childText("guid")
	title := item.childText("title")
	address := item.childText("link")
	if identifier == "" || title == "" || address == "" {
		return ads.Ad{}, true
	}
	places := item.locations(nil)
	if len(places) == 0 {
		return ads.Ad{}, false
	}
	date := item.childText("pubDate")
	published := savedDate(date)
	if published == nil {
		if moment, err := time.Parse(time.RFC1123Z, date); err == nil {
			published = new(database.FormatTime(moment))
		}
	}
	name := source.Name()
	return ads.Ad{
		ID: name + ":" + identifier, Source: name, SourceID: identifier,
		Title: title, URL: address, Company: source.feed.Company, Location: feedPlaces(places),
		Description: new(pagetext.PlainText(item.childText("description"))), Published: published,
	}, false
}
