package config

import (
	"cmp"
	"math/big"
	"slices"
	"strconv"
	"strings"

	jobroles "github.com/dahl-jar/jobranger/cli/internal/job-roles"
)

type Config struct {
	Profile  Profile
	Targets  Targets
	Sources  Sources
	Schedule Schedule
	Model    Model
	Notify   Notify
	Language string
}

type Profile struct {
	Path             string
	CVName, CVReadAt *string
}

type Targets struct {
	Subfields []string
	Limits    Limits
	Places    []string
	Relocate  bool
}

type Limits struct {
	Levels, Years []string
	HideMasters   bool
}

type Sources struct {
	Nav, Employers, Finn, LinkedIn bool
	EmployerFeeds                  []Feed
}

type Feed struct{ Kind, Key, Company, Board string }

type Schedule struct{ Times []string }

type Model struct {
	OllamaURL, Provider string
	Model               *string
	MonthlyLimitUSD     *big.Rat
	Price               *Price
}

type Price struct{ InputPerMtok, OutputPerMtok *big.Rat }

type Notify struct {
	Website bool
	Email   Email
}

type Email struct {
	On                        bool
	Address                   *string
	Via                       string
	SMTPURL, SMTPUser, Sender *string
}

const (
	versionKey  = "version"
	profileKey  = "profile"
	targetsKey  = "targets"
	sourcesKey  = "sources"
	scheduleKey = "schedule"
	modelKey    = "model"
	notifyKey   = "notify"
	languageKey = "language"
)

const (
	pathKey     = "path"
	cvNameKey   = "cv_name"
	cvReadAtKey = "cv_read_at"
)

const (
	subfieldsKey = "subfields"
	limitsKey    = "limits"
	placesKey    = "places"
	relocateKey  = "relocate"
)

const (
	levelsKey      = "levels"
	yearsKey       = "years"
	hideMastersKey = "hide_masters"
)

const (
	navKey           = "nav"
	employersKey     = "employers"
	finnKey          = "finn"
	linkedinKey      = "linkedin"
	employerFeedsKey = "employer_feeds"
)

const (
	kindKey    = "kind"
	feedKey    = "key"
	companyKey = "company"
	boardKey   = "board"
)

const timesKey = "times"

const (
	providerKey        = "provider"
	ollamaURLKey       = "ollama_url"
	monthlyLimitUSDKey = "monthly_limit_usd"
	priceKey           = "price"
)

const (
	inputPerMtokKey  = "input_per_mtok"
	outputPerMtokKey = "output_per_mtok"
)

const (
	websiteKey = "website"
	emailKey   = "email"
)

const (
	onKey       = "on"
	addressKey  = "address"
	viaKey      = "via"
	smtpURLKey  = "smtp_url"
	smtpUserKey = "smtp_user"
	senderKey   = "sender"
)

func Parse(text string, fileName string, home string) (Config, error) {
	rootNode, problems := document(text, fileName)
	if len(problems) > 0 {
		return Config{}, &InvalidError{Problems: problems}
	}
	parent := section{problems: &problems}
	root := parent.open(rootNode, fileName, versionKey, profileKey, targetsKey, sourcesKey, scheduleKey, modelKey, notifyKey, languageKey)
	if root == nil {
		return Config{}, &InvalidError{Problems: problems}
	}
	result := settings(root, home)
	problems = append(problems, validate(result)...)
	if len(problems) > 0 {
		return Config{}, &InvalidError{Problems: problems}
	}
	return result, nil
}

func settings(root *section, home string) Config {
	root.choice(versionKey, "1")
	var result Config
	if profile := root.requiredChild(profileKey, pathKey, cvNameKey, cvReadAtKey); profile != nil {
		result.Profile = Profile{Path: expand(profile.required(pathKey), home), CVName: profile.text(cvNameKey), CVReadAt: profile.text(cvReadAtKey)}
	}
	result.Targets = root.targets()
	result.Sources = root.sources()
	if schedule := root.child(scheduleKey, timesKey); schedule != nil {
		result.Schedule.Times = schedule.texts(timesKey)
	}
	if result.Schedule.Times == nil {
		result.Schedule.Times = []string{"03:00", "15:00"}
	}
	result.Model = root.model()
	result.Notify = root.notify()
	result.Language = root.choice(languageKey, "en", "nb")
	return result
}

func expand(path, home string) string {
	if path == "~" {
		return home
	}
	rest, ok := strings.CutPrefix(path, "~/")
	if !ok {
		return path
	}
	if rest == "" {
		return home
	}
	if strings.HasPrefix(rest, "/") || home == "" {
		return rest
	}
	return strings.TrimSuffix(home, "/") + "/" + rest
}

func (parent section) targets() Targets {
	result := Targets{Relocate: true, Limits: Limits{Levels: []string{jobroles.Junior, jobroles.Mid, jobroles.NoLevel}, Years: []string{jobroles.ZeroToOne, jobroles.OneToThree}, HideMasters: true}}
	targets := parent.child(targetsKey, subfieldsKey, limitsKey, placesKey, relocateKey)
	if targets == nil {
		return result
	}
	result.Subfields = targets.texts(subfieldsKey, jobroles.Roles()...)
	if limits := targets.child(limitsKey, levelsKey, yearsKey, hideMastersKey); limits != nil {
		result.Limits.Levels = sorted(limits.texts(levelsKey, jobroles.Levels()...), result.Limits.Levels)
		result.Limits.Years = sorted(limits.texts(yearsKey, jobroles.YearBands()...), result.Limits.Years)
		result.Limits.HideMasters = limits.flagOrTrue(hideMastersKey)
	}
	result.Places = places(targets.texts(placesKey))
	result.Relocate = targets.flagOrTrue(relocateKey)
	return result
}

func sorted(values, fallback []string) []string {
	if values == nil {
		return fallback
	}
	unique := values[:0]
	for _, value := range values {
		if !slices.Contains(unique, value) {
			unique = append(unique, value)
		}
	}
	slices.Sort(unique)
	return unique
}

func places(values []string) []string {
	seen := make(map[string]bool)
	result := values[:0]
	for _, value := range values {
		place := strings.TrimSpace(value)
		key := strings.ToUpper(place)
		if place != "" && !seen[key] {
			seen[key] = true
			result = append(result, place)
		}
	}
	return result
}

func (parent section) sources() Sources {
	sources := parent.child(sourcesKey, navKey, employersKey, finnKey, linkedinKey, employerFeedsKey)
	if sources == nil {
		return Sources{Nav: true, Employers: true}
	}
	return Sources{Nav: sources.flagOrTrue(navKey), Employers: sources.flagOrTrue(employersKey), Finn: sources.flag(finnKey), LinkedIn: sources.flag(linkedinKey), EmployerFeeds: sources.feeds()}
}

func (parent section) feeds() []Feed {
	nodes := parent.list(employerFeedsKey)
	if nodes == nil {
		return nil
	}
	var items []*section
	for i, node := range nodes {
		path := location(location(parent.path, employerFeedsKey), strconv.Itoa(i))
		if item := parent.open(node, path, kindKey, feedKey, companyKey, boardKey); item != nil {
			items = append(items, item)
		}
	}
	feeds := make([]Feed, 0, len(items))
	for _, item := range items {
		feed := Feed{Kind: item.choice(kindKey, "ashby", "teamtailor"), Key: item.required(feedKey), Company: item.required(companyKey), Board: item.required(boardKey)}
		if feed.Kind != "" && feed.Key != "" && feed.Company != "" && feed.Board != "" {
			feeds = append(feeds, feed)
		}
	}
	return feeds
}

func (parent section) model() Model {
	result := Model{OllamaURL: "http://localhost:11434"}
	model := parent.child(modelKey, providerKey, modelKey, ollamaURLKey, monthlyLimitUSDKey, priceKey)
	if model == nil {
		return result
	}
	if value := model.text(ollamaURLKey); value != nil {
		result.OllamaURL, _ = OllamaRoot(*value)
	}
	result.Provider = model.choice(providerKey, "anthropic", "openai", "openrouter", "ollama")
	result.Model = model.text(modelKey)
	result.MonthlyLimitUSD = model.amount(monthlyLimitUSDKey)
	if price := model.child(priceKey, inputPerMtokKey, outputPerMtokKey); price != nil {
		input := price.requiredAmount(inputPerMtokKey)
		output := price.requiredAmount(outputPerMtokKey)
		if input != nil && output != nil {
			result.Price = &Price{InputPerMtok: input, OutputPerMtok: output}
		}
	}
	return result
}

func (parent section) notify() Notify {
	result := Notify{Website: true, Email: Email{Via: "smtp"}}
	notify := parent.child(notifyKey, websiteKey, emailKey)
	if notify == nil {
		return result
	}
	result.Website = notify.flagOrTrue(websiteKey)
	if email := notify.child(emailKey, onKey, addressKey, viaKey, smtpURLKey, smtpUserKey, senderKey); email != nil {
		result.Email = Email{On: email.flag(onKey), Address: email.text(addressKey), Via: cmp.Or(email.choice(viaKey, "smtp", "resend"), "smtp"), SMTPURL: email.text(smtpURLKey), SMTPUser: email.text(smtpUserKey), Sender: email.text(senderKey)}
	}
	return result
}
