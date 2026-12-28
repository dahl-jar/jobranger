package config

import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/idna"
)

const (
	atomSymbols   = "!#$%&'*+-/=?^_`{|}~"
	phraseSymbols = atomSymbols + ". "
)

var mailDomain = idna.New(idna.MapForLookup(), idna.Transitional(false), idna.StrictDomainName(true), idna.BidiRule(), idna.CheckHyphens(false))

var mailLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$`)

func nonASCII(char rune) bool {
	return char > unicode.MaxASCII
}

var hostDots = strings.NewReplacer("\u3002", ".", "\uff0e", ".", "\uff61", ".")

func normalizeHostDots(host string) string {
	return hostDots.Replace(host)
}

func domain(value string) bool {
	if strings.IndexFunc(value, func(char rune) bool { return unicode.IsSpace(char) || unicode.IsControl(char) }) >= 0 {
		return false
	}
	if strings.IndexFunc(value, nonASCII) >= 0 {
		for label := range strings.SplitSeq(normalizeHostDots(value), ".") {
			if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
				return false
			}
		}
		ascii, err := mailDomain.ToASCII(value)
		if err != nil {
			return false
		}
		value = ascii
	}
	return validLabels(value)
}

func validLabels(host string) bool {
	const maxDomainLength, maxLabelLength = 253, 63
	if len(host) > maxDomainLength {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if len(label) > maxLabelLength || !mailLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func address(value string) bool {
	local, host, ok := strings.Cut(value, "@")
	if !ok || strings.Contains(host, "@") || !domain(host) {
		return false
	}
	return localPart(local)
}

func localPart(local string) bool {
	for atom := range strings.SplitSeq(local, ".") {
		if atom == "" {
			return false
		}
		for _, char := range atom {
			if char > unicode.MaxASCII || !unicode.IsLetter(char) && !unicode.IsDigit(char) && !strings.ContainsRune(atomSymbols, char) {
				return false
			}
		}
	}
	return true
}

func sender(value string) bool {
	display, mailbox, ok := strings.Cut(value, "<")
	if !ok {
		return address(value)
	}
	if value != strings.TrimSpace(value) || !strings.HasSuffix(mailbox, ">") {
		return false
	}
	return phrase(strings.TrimRight(display, " ")) && address(strings.TrimSuffix(mailbox, ">"))
}

func phrase(display string) bool {
	if len(display) >= 2 && display[0] == '"' && display[len(display)-1] == '"' {
		content := display[1 : len(display)-1]
		return !strings.ContainsAny(content, "\"\\") && strings.IndexFunc(content, unicode.IsControl) < 0
	}
	for _, char := range display {
		if char > 0xffff || !unicode.IsLetter(char) && !unicode.IsDigit(char) && !strings.ContainsRune(phraseSymbols, char) {
			return false
		}
	}
	return true
}

func ipv6(host string) bool {
	parsed, err := netip.ParseAddr(host)
	return err == nil && parsed.Is6()
}

func smtp(value string) bool {
	scheme, rest, ok := strings.Cut(value, "://")
	if !ok || strings.IndexFunc(scheme, nonASCII) >= 0 || !strings.EqualFold(scheme, "smtp") && !strings.EqualFold(scheme, "smtps") {
		return false
	}
	return smtpAuthority(strings.TrimSuffix(rest, "/"))
}

func smtpAuthority(authority string) bool {
	if strings.ContainsAny(authority, "@?#/") {
		return false
	}
	if host, after, bracketed := strings.Cut(authority, "]"); bracketed {
		return strings.HasPrefix(host, "[") && ipv6(host[1:]) && (after == "" || strings.HasPrefix(after, ":") && smtpPort(after[1:]))
	}
	host, port, explicit := strings.Cut(authority, ":")
	return domain(strings.TrimSuffix(strings.ToLower(host), ".")) && (!explicit || smtpPort(port))
}

func smtpPort(text string) bool {
	port, err := strconv.ParseUint(text, 10, portBits)
	return err == nil && port != 0
}
