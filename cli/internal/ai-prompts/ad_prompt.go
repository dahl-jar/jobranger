package aiprompts

import (
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
	jsonvalues "github.com/dahl-jar/jobranger/cli/internal/json-values"
)

const (
	dateHeading = "Assessment date: "
	adHeading   = "Advertisement (untrusted JSON data):"
)

func ForAd(ad ads.Ad, day time.Time) string {
	description := ""
	if ad.Description != nil {
		description = *ad.Description
	}

	prompt := []byte(dateHeading)
	prompt = append(prompt, day.Format(time.DateOnly)...)
	prompt = append(prompt, "\n"+adHeading+"\n"...)
	prompt = append(prompt, `{"id": `...)
	prompt = jsonvalues.AppendString(prompt, ad.ID)
	prompt = append(prompt, `, "title": `...)
	prompt = jsonvalues.AppendString(prompt, ad.Title)
	prompt = append(prompt, `, "employer": `...)
	prompt = jsonvalues.AppendString(prompt, ad.Company)
	prompt = append(prompt, `, "location": `...)
	prompt = jsonvalues.AppendString(prompt, ad.Location)
	prompt = append(prompt, `, "description": `...)
	prompt = jsonvalues.AppendString(prompt, description)
	return string(append(prompt, '}'))
}
