package pagetext

import (
	"regexp"
	"strings"
)

const trackingPrefix = "utm_"

var schemeStart = regexp.MustCompile("^[A-Za-z][A-Za-z0-9+.-]*:")

func ComparableURL(address string) string {
	address = strings.TrimSpace(address)
	scheme := schemeStart.FindString(address)
	remainder, _, _ := strings.Cut(address[len(scheme):], "#")
	path, query, _ := strings.Cut(remainder, "?")
	var authority string
	if location, ok := strings.CutPrefix(path, "//"); ok {
		authority, _, _ = strings.Cut(location, "/")
		path = location[len(authority):]
	}
	path = strings.TrimRight(path, "/")
	query = untracked(query)
	if authority == "" && path == "" && query == "" {
		return ""
	}
	if query != "" {
		query = "?" + query
	}
	if strings.HasPrefix(address, "?") {
		return query
	}
	return strings.ToLower(strings.TrimSuffix(scheme, ":")) + "://" + strings.ToLower(authority) + path + query
}

func untracked(query string) string {
	var result strings.Builder
	var retained bool
	for field := range strings.SplitSeq(query, "&") {
		if len(field) >= len(trackingPrefix) && strings.EqualFold(field[:len(trackingPrefix)], trackingPrefix) {
			continue
		}
		if retained {
			result.WriteByte('&')
		}
		result.WriteString(field)
		retained = true
	}
	return result.String()
}
