package jobsources

import (
	"regexp"
	"strings"

	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
)

const (
	entityMarker                               = "data-entity-urn="
	linkedInMissingCards       invalidResponse = "linkedin search page has no job cards"
	linkedInMissingDescription invalidResponse = "linkedin posting has no description"
)

var (
	linkedInHead        = regexp.MustCompile(`^"urn:li:jobPosting:([0-9]+)"`)
	linkedInTitle       = regexp.MustCompile(`(?s)base-search-card__title">(.*?)</h3>`)
	linkedInCompany     = regexp.MustCompile(`(?s)base-search-card__subtitle">(.*?)</h4>`)
	linkedInLocation    = regexp.MustCompile(`(?s)job-search-card__location">(.*?)</span>`)
	linkedInDate        = regexp.MustCompile(`<time class="job-search-card__listdate[^"]*" datetime="([^"]+)"`)
	linkedInDescription = regexp.MustCompile(`(?s)show-more-less-html__markup[^>]*>(.*?)</div>`)
	linkedInCriteria    = regexp.MustCompile(`(?s)description__job-criteria-subheader">(.*?)</h3>\s*<span class="description__job-criteria-text[^"]*">(.*?)</span>`)
)

type linkedInCard struct {
	id string
	failedAd
}

func linkedInCards(page string) ([]linkedInCard, error) {
	var cards []linkedInCard
	_, entities, _ := strings.Cut(page, entityMarker)
	for entity := range strings.SplitSeq(entities, entityMarker) {
		head := linkedInHead.FindStringSubmatch(entity)
		if head == nil {
			continue
		}

		body := entity[len(head[0]):]
		card := linkedInCard{
			id:       linkedInPrefix + head[1],
			Title:    linkedInField(body, linkedInTitle),
			Company:  linkedInField(body, linkedInCompany),
			Location: linkedInField(body, linkedInLocation),
		}
		if date := linkedInDate.FindStringSubmatch(body); date != nil {
			card.Published = savedDate(date[1])
		}
		cards = append(cards, card)
	}

	if len(cards) == 0 && pagetext.PlainText(page) != "" {
		return nil, linkedInMissingCards
	}
	return cards, nil
}

func linkedInField(body string, pattern *regexp.Regexp) string {
	match := pattern.FindStringSubmatch(body)
	if match == nil {
		return ""
	}
	return pagetext.PlainText(match[1])
}

func linkedInPosting(page string) (description string, keep bool, err error) {
	match := linkedInDescription.FindStringSubmatch(page)
	if match == nil {
		return "", false, linkedInMissingDescription
	}
	description = pagetext.PlainText(match[1])

	var employment string
	for {
		criterion := linkedInCriteria.FindStringSubmatchIndex(page)
		if criterion == nil {
			break
		}
		heading := pagetext.PlainText(page[criterion[2]:criterion[3]])
		value := pagetext.PlainText(page[criterion[4]:criterion[5]])
		if heading == "Employment type" {
			employment = value
		}
		page = page[criterion[1]:]
	}

	switch employment {
	case "", "Full-time", "Internship", "Temporary":
		return description, true, nil
	default:
		return description, false, nil
	}
}
