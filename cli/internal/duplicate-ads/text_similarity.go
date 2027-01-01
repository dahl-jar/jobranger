package duplicateads

import (
	"slices"

	unicodetext "github.com/dahl-jar/jobranger/cli/internal/unicode-text"
)

const scoreLimit = 20_000

func prefix(text []rune) []rune {
	return text[:min(len(text), scoreLimit)]
}

func TextSimilarity(left, right string) float64 {
	return score([]rune(unicodetext.Head(left, scoreLimit)), []rune(unicodetext.Head(right, scoreLimit)))
}

type span struct {
	leftStart, leftEnd, rightStart, rightEnd int
}

type block struct {
	leftStart, rightStart, size int
}

type run struct {
	end, size int
}

func longest(left []rune, positions map[rune][]int, row []run, bounds span) block {
	clear(row[bounds.rightStart:bounds.rightEnd])
	var best block
	for i := bounds.leftStart; i < bounds.leftEnd; i++ {
		indices := positions[left[i]]
		end, _ := slices.BinarySearch(indices, bounds.rightEnd)
		for position := end - 1; position >= 0; position-- {
			rightIndex := indices[position]
			if rightIndex < bounds.rightStart {
				break
			}
			size := 1
			if rightIndex > bounds.rightStart && row[rightIndex-1].end == i {
				size += row[rightIndex-1].size
			}
			row[rightIndex] = run{end: i + 1, size: size}
			leftStart, rightStart := i+1-size, rightIndex+1-size
			if size > best.size || (size == best.size && leftStart == best.leftStart && rightStart < best.rightStart) {
				best = block{leftStart, rightStart, size}
			}
		}
	}
	return best
}

func score(left, right []rune) float64 {
	if slices.Equal(left, right) {
		return 1
	}
	positions := make(map[rune][]int)
	for i, letter := range right {
		positions[letter] = append(positions[letter], i)
	}
	row := make([]run, len(right))
	pending := []span{{0, len(left), 0, len(right)}}
	matched := 0
	for len(pending) > 0 {
		last := len(pending) - 1
		bounds := pending[last]
		pending = pending[:last]
		match := longest(left, positions, row, bounds)
		if match.size == 0 {
			continue
		}
		matched += match.size
		leftEnd, rightEnd := match.leftStart+match.size, match.rightStart+match.size
		if leftEnd < bounds.leftEnd && rightEnd < bounds.rightEnd {
			pending = append(pending, span{leftEnd, bounds.leftEnd, rightEnd, bounds.rightEnd})
		}
		if bounds.leftStart < match.leftStart && bounds.rightStart < match.rightStart {
			pending = append(pending, span{bounds.leftStart, match.leftStart, bounds.rightStart, match.rightStart})
		}
	}
	return 2 * float64(matched) / float64(len(left)+len(right))
}
