package jobsources

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	"github.com/dahl-jar/jobranger/cli/internal/database"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
)

const (
	finnPrefix   = Finn + ":"
	postingStart = `<script type="application/ld+json">`
	scriptEnd    = "</script>"
)

const (
	finnMissingScript      invalidResponse = "data-react-query-state script tag not found"
	finnInvalidBase64      invalidResponse = "react-query state is not base64"
	finnInvalidEncoding    invalidResponse = "json body is not UTF-8"
	finnInvalidJSON        invalidResponse = "invalid react-query JSON"
	finnMissingQuery       invalidResponse = "no query with docs found in react-query state"
	finnMissingMetadata    invalidResponse = "search state has no metadata"
	finnMissingSize        invalidResponse = "search state has no result_size"
	finnMissingPaging      invalidResponse = "search state has no paging"
	finnInvalidCount       invalidResponse = "search state match_count is not a whole number"
	finnInvalidLast        invalidResponse = "search state last is not a whole number"
	finnInvalidDocs        invalidResponse = "docs is not a list"
	finnMissingID          invalidResponse = "search doc has no id"
	finnMissingDescription invalidResponse = "no JobPosting ld+json or import-decoration text found"
)

var (
	finnStateTag = regexp.MustCompile(`<script[^>]*data-react-query-state[^>]*>([^<]+)</script>`)
	importedText = regexp.MustCompile(`(?s)<div[^>]*class="[^"]*import-decoration[^"]*"[^>]*>(.*?)</section>`)
	finnLink     = regexp.MustCompile(`\\"applicationUrl\\",\\"(https?://.+?)\\"`)
)

func searchState(page string) (jsonvalues.Fields, error) {
	match := finnStateTag.FindStringSubmatch(page)
	if match == nil {
		return nil, finnMissingScript
	}
	body, err := base64.StdEncoding.DecodeString(strings.TrimSpace(match[1]))
	if err != nil {
		return nil, finnInvalidBase64
	}
	if !utf8.Valid(body) {
		return nil, finnInvalidEncoding
	}
	document, ok := jsonvalues.ReadDocument(body)
	if !ok {
		return nil, finnInvalidJSON
	}
	root, _ := jsonvalues.ReadFields(document)
	for _, query := range root.Items("queries") {
		state, _ := query.Fields("state")
		data, _ := state.Fields("data")
		if _, found := data["docs"]; found {
			return data, nil
		}
	}
	return nil, finnMissingQuery
}

func (scan *finnScan) readSearch(page string) (int, int, error) {
	data, err := searchState(page)
	if err != nil {
		return 0, 0, err
	}
	count, last, err := finnBounds(data)
	if err != nil {
		return 0, 0, err
	}
	docs, ok := jsonvalues.ReadItems(data["docs"])
	if !ok {
		return 0, 0, finnInvalidDocs
	}
	for _, item := range docs {
		doc, ok := jsonvalues.ReadFields(item)
		if !ok {
			return 0, 0, finnMissingID
		}
		ad, err := finnListing(doc)
		if err != nil {
			return 0, 0, err
		}
		if _, found := scan.latest[ad.ID]; !found {
			scan.ids = append(scan.ids, ad.ID)
		}
		scan.latest[ad.ID] = ad
		scan.titles[ad.ID], _ = doc.Text("job_title")
		scan.trackOldest(ad.Published)
	}
	return count, last, nil
}

func finnCount(metadata jsonvalues.Fields, group, key string) (int, error) {
	fields, ok := metadata.Fields(group)
	if !ok {
		if group == "paging" {
			return 0, finnMissingPaging
		}
		return 0, finnMissingSize
	}
	number, err := strconv.ParseInt(string(fields[key]), 10, 32)
	if err != nil {
		if key == "last" {
			return 0, finnInvalidLast
		}
		return 0, finnInvalidCount
	}
	return int(number), nil
}

func finnListing(doc jsonvalues.Fields) (ads.Ad, error) {
	sourceID, _ := doc.FilledText("id")
	if doc["id"].Kind() == '0' {
		sourceID = string(doc["id"])
	}
	if _, ok := numericID(sourceID); !ok {
		return ads.Ad{}, finnMissingID
	}
	title, _ := doc.Text("heading")
	company, _ := doc.Text("company_name")
	location, _ := doc.Text("location")
	address, _ := doc.Text("canonical_url")
	return ads.Ad{
		ID: finnPrefix + sourceID, Source: Finn, SourceID: sourceID,
		Title: title, Company: company, Location: location, URL: address,
		Published: epochText(doc["published"]), Deadline: epochText(doc["deadline"]),
	}, nil
}

func epochText(value jsontext.Value) *string {
	milliseconds, err := strconv.ParseInt(string(value), 10, 64)
	if err != nil {
		return nil
	}
	moment := time.UnixMilli(milliseconds).UTC()
	if moment.Year() < 1 || moment.Year() > 9999 {
		return nil
	}
	return new(database.FormatTime(moment))
}

func finnDescription(page string) (string, error) {
	remaining := page
	for {
		_, after, found := strings.Cut(remaining, postingStart)
		if !found {
			break
		}
		block, rest, closed := strings.Cut(after, scriptEnd)
		if !closed {
			break
		}
		if text := postingText(block); text != "" {
			return text, nil
		}
		remaining = rest
	}
	if match := importedText.FindStringSubmatch(page); match != nil {
		if text := pagetext.PlainText(match[1]); text != "" {
			return text, nil
		}
	}
	return "", finnMissingDescription
}

func postingText(block string) string {
	document, ok := jsonvalues.ReadDocument([]byte(block))
	if !ok {
		return ""
	}
	if outer, ok := jsonvalues.ReadFields(document); ok {
		document = outer["script:ld+json"]
	}
	items, ok := jsonvalues.ReadItems(document)
	if !ok {
		items = []jsontext.Value{document}
	}
	for _, item := range items {
		fields, _ := jsonvalues.ReadFields(item)
		kind, _ := fields.Text("@type")
		if kind != "JobPosting" {
			continue
		}
		if description, ok := fields.FilledText("description"); ok {
			if text := pagetext.PlainText(description); text != "" {
				return text
			}
		}
	}
	return ""
}

func finnApplyURL(page string) *string {
	match := finnLink.FindStringSubmatch(page)
	if match == nil {
		return nil
	}
	address := match[1]
	for range 2 {
		decoded, ok := jsonvalues.ReadString(jsontext.Value(`"` + address + `"`))
		if !ok {
			return nil
		}
		address = decoded
	}
	return &address
}

func finnBounds(data jsonvalues.Fields) (int, int, error) {
	metadata, ok := data.Fields("metadata")
	if !ok {
		return 0, 0, finnMissingMetadata
	}
	count, err := finnCount(metadata, "result_size", "match_count")
	if err != nil {
		return 0, 0, err
	}
	last, err := finnCount(metadata, "paging", "last")
	return count, last, err
}

func (scan *finnScan) trackOldest(date *string) {
	if date != nil {
		published, err := time.Parse(time.RFC3339Nano, *date)
		if err == nil && (scan.oldest.IsZero() || published.Before(scan.oldest)) {
			scan.oldest = published.UTC()
		}
	}
}
