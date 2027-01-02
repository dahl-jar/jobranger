package config

import (
	"math/big"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	emailPath      = "notify.email"
	MaxAmountUSD   = 1000000
	minutesPerHour = 60
	minutesPerDay  = 1440
	minGapMinutes  = 120
	portBits       = 16
)

func validate(settings Config) []Problem {
	problems := runTimes(settings.Schedule.Times)
	model := settings.Model
	problems = appendAmount(problems, "model.monthly_limit_usd", model.MonthlyLimitUSD)
	if price := model.Price; price != nil {
		problems = appendAmount(problems, "model.price.input_per_mtok", price.InputPerMtok)
		problems = appendAmount(problems, "model.price.output_per_mtok", price.OutputPerMtok)
	}
	if _, ok := OllamaRoot(model.OllamaURL); !ok {
		problems = append(problems, Problem{Location: "model.ollama_url", Kind: NotOllamaURL})
	}
	return append(problems, emailProblems(settings.Notify.Email)...)
}

func appendAmount(problems []Problem, path string, value *big.Rat) []Problem {
	if value != nil && (value.Sign() < 0 || value.Cmp(big.NewRat(MaxAmountUSD, 1)) > 0) {
		return append(problems, Problem{Location: path, Kind: AmountOutOfRange})
	}
	return problems
}

func emailProblems(email Email) []Problem {
	var problems []Problem
	if email.Address != nil && !address(*email.Address) {
		problems = append(problems, Problem{Location: emailPath + ".address", Kind: NotAddress})
	}
	if email.Sender != nil && !sender(*email.Sender) {
		problems = append(problems, Problem{Location: emailPath + ".sender", Kind: NotSender})
	}
	if email.SMTPURL != nil && !smtp(*email.SMTPURL) {
		problems = append(problems, Problem{Location: emailPath + ".smtp_url", Kind: NotSMTPURL})
	}
	return append(problems, missingEmailSettings(email)...)
}

func missingEmailSettings(email Email) []Problem {
	var problems []Problem
	if email.On && email.Address == nil {
		problems = append(problems, Problem{Location: emailPath, Kind: AddressMissing})
	}
	if email.On && email.Via == "smtp" && email.SMTPURL == nil {
		problems = append(problems, Problem{Location: emailPath, Kind: SMTPURLMissing})
	}
	return problems
}

func minuteOfDay(value string) (int, bool) {
	if len(value) != len("00:00") || value[2] != ':' || strings.ContainsAny(value, "+-") {
		return 0, false
	}
	hour, err := strconv.Atoi(value[:2])
	if err != nil || hour >= 24 {
		return 0, false
	}
	minute, err := strconv.Atoi(value[3:])
	if err != nil || minute >= minutesPerHour {
		return 0, false
	}
	return hour*minutesPerHour + minute, true
}

func runTimes(times []string) []Problem {
	const path = "schedule.times"
	var problems []Problem
	var minutes []int
	for i, value := range times {
		minute, ok := minuteOfDay(value)
		if !ok {
			problems = append(problems, Problem{Location: location(path, strconv.Itoa(i)), Kind: RunTimeFormat})
			continue
		}
		minutes = append(minutes, minute)
	}
	if len(minutes) < 2 {
		return problems
	}
	slices.Sort(minutes)
	previous := minutes[len(minutes)-1] - minutesPerDay
	for _, minute := range minutes {
		if minute-previous < minGapMinutes {
			return append(problems, Problem{Location: path, Kind: RunTimesTooClose})
		}
		previous = minute
	}
	return problems
}

var percentEscape = regexp.MustCompile(`%[[:xdigit:]]{2}|%`)

func escapePercent(value string) string {
	return percentEscape.ReplaceAllStringFunc(value, func(match string) string {
		if match == "%" {
			return "%25"
		}
		return match
	})
}

var loginEscape = regexp.MustCompile("[ ^{}|\"<>\\[\\]`]|[^[:ascii:]]")

func escapedURL(value string) string {
	scheme, rest, ok := strings.Cut(value, "://")
	if !ok {
		return value
	}
	authority, fragment, hasFragment := strings.Cut(rest, "#")
	authority, query, hasQuery := strings.Cut(authority, "?")
	authority, path, hasPath := strings.Cut(authority, "/")
	if separator := strings.LastIndexByte(authority, '@'); separator >= 0 {
		login := escapePercent(authority[:separator])
		authority = loginEscape.ReplaceAllStringFunc(login, url.PathEscape) + authority[separator:]
	}
	result := scheme + "://" + authority
	if hasPath {
		result += "/" + escapePercent(path)
	}
	if hasQuery {
		result += "?" + query
	}
	if hasFragment {
		result += "#" + escapePercent(fragment)
	}
	return result
}

func OllamaRoot(value string) (string, bool) {
	trimmed := strings.Trim(value, asciiSpace)
	_, rest, _ := strings.Cut(trimmed, "://")
	if end := strings.IndexAny(rest, "/?#"); end >= 0 && strings.Contains(rest[end:], "@") {
		return value, false
	}
	parsed, err := url.Parse(escapedURL(trimmed))
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Hostname() == "" {
		return value, false
	}
	host, ok := ollamaHost(parsed)
	if !ok {
		return value, false
	}
	parsed.Host = host
	normalized := parsed.ResolveReference(parsed)
	path := strings.TrimRight(normalized.EscapedPath(), "/")
	for strings.HasSuffix(path, "/v1") {
		path = strings.TrimRight(strings.TrimSuffix(path, "/v1"), "/")
	}
	normalized.RawPath = path
	normalized.Path, err = url.PathUnescape(path)
	if err != nil {
		return value, false
	}
	return normalized.String(), true
}

func invalidHost(host string) bool {
	host = normalizeHostDots(host)
	return strings.ContainsAny(host, "[]:") || strings.HasPrefix(host, ".") || strings.Contains(host, "..")
}

func ollamaHost(parsed *url.URL) (string, bool) {
	host := strings.ToLower(parsed.Hostname())
	if strings.HasPrefix(parsed.Host, "[") {
		if !ipv6(host) {
			return "", false
		}
		host = "[" + host + "]"
	} else if invalidHost(host) {
		return "", false
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, portBits)
		if err != nil {
			return "", false
		}
		defaultPort := parsed.Scheme == "http" && number == 80 || parsed.Scheme == "https" && number == 443
		if !defaultPort {
			host += ":" + strconv.FormatUint(number, 10)
		}
	}
	return host, true
}
