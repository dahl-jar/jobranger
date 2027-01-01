package duplicateads

import (
	"maps"
	"slices"
	"strings"

	"github.com/dahl-jar/jobranger/cli/internal/ads"
)

const (
	vacancyOverlap = 0.90
	relatedText    = 0.50
	copyText       = 0.92
)

type heads struct {
	profiles                    []*profile
	byAddress, byKey, byCompany map[string][]int
}

func newHeads() heads {
	return heads{byAddress: make(map[string][]int), byKey: make(map[string][]int), byCompany: make(map[string][]int)}
}

func (index *heads) add(candidate *profile) {
	position := len(index.profiles)
	index.profiles = append(index.profiles, candidate)
	if candidate.address != "" {
		index.byAddress[candidate.address] = append(index.byAddress[candidate.address], position)
	}
	index.byKey[candidate.key] = append(index.byKey[candidate.key], position)
	for word := range candidate.company {
		index.byCompany[word] = append(index.byCompany[word], position)
	}
}

func (index *heads) candidates(candidate *profile) []int {
	positions := slices.Clone(index.byKey[candidate.key])
	positions = append(positions, index.byAddress[candidate.address]...)
	for word := range candidate.company {
		positions = append(positions, index.byCompany[word]...)
	}
	slices.Sort(positions)
	return slices.Compact(positions)
}

func Groups(items []ads.Ad) [][]ads.Ad {
	ordered := make([]*profile, len(items))
	for i, item := range items {
		ordered[i] = describe(item)
	}
	slices.SortStableFunc(ordered, func(left, right *profile) int {
		switch {
		case len(left.cities) == 0 && len(right.cities) > 0:
			return 1
		case len(left.cities) > 0 && len(right.cities) == 0:
			return -1
		default:
			return strings.Compare(left.ad.ID, right.ad.ID)
		}
	})
	index := newHeads()
	var groups [][]ads.Ad
nextAd:
	for _, candidate := range ordered {
		item := candidate.ad
		for _, position := range index.candidates(candidate) {
			if candidate.duplicate(index.profiles[position]) {
				groups[position] = append(groups[position], item)
				continue nextAd
			}
		}
		index.add(candidate)
		groups = append(groups, []ads.Ad{item})
	}
	return groups
}

func SplitReported(items, reported []ads.Ad) (remaining []ads.Ad, covered []string) {
	index := newHeads()
	for _, item := range reported {
		index.add(describe(item))
	}
nextAd:
	for _, item := range items {
		candidate := describe(item)
		for _, position := range index.candidates(candidate) {
			if candidate.vacancy(index.profiles[position]) {
				covered = append(covered, item.ID)
				continue nextAd
			}
		}
		remaining = append(remaining, item)
	}
	return remaining, covered
}

func (candidate *profile) duplicate(other *profile) bool {
	return (candidate.address != "" && candidate.address == other.address) || candidate.vacancy(other) || candidate.nearCopy(other)
}

func (candidate *profile) bothLong(other *profile) bool {
	candidate.description()
	other.description()
	return len(candidate.text) >= longText && len(other.text) >= longText
}

func (candidate *profile) vacancy(other *profile) bool {
	if !candidate.cities.overlaps(other.cities) {
		return false
	}
	if candidate.key != other.key {
		if !candidate.company.matches(other.company) {
			return false
		}
		if candidate.title != other.title {
			return candidate.bothLong(other) && candidate.sameRole(other) && candidate.sharedPhrases(other) >= vacancyOverlap
		}
	}
	return !candidate.bothLong(other) || candidate.similar(other, relatedText)
}

func (candidate *profile) nearCopy(other *profile) bool {
	return maps.Equal(candidate.cities, other.cities) && candidate.company.matches(other.company) &&
		candidate.bothLong(other) && candidate.sameRole(other) && candidate.similar(other, copyText)
}

func (candidate *profile) sharedPhrases(other *profile) float64 {
	candidate.wording()
	other.wording()
	if len(candidate.phrases) == 0 || len(other.phrases) == 0 {
		return 0
	}
	shared := 0
	for phrase := range candidate.phrases {
		if other.phrases[phrase] {
			shared++
		}
	}
	return float64(shared) / float64(len(candidate.phrases)+len(other.phrases)-shared)
}

func (candidate *profile) similar(other *profile, floor float64) bool {
	left, right := prefix(candidate.text), prefix(other.text)
	if slices.Equal(left, right) {
		return true
	}
	combined := float64(len(left) + len(right))
	if 2*float64(min(len(left), len(right)))/combined < floor {
		return false
	}
	shared := 0
	for letter, count := range candidate.counts {
		shared += min(count, other.counts[letter])
	}
	return 2*float64(shared)/combined >= floor && score(left, right) >= floor
}
