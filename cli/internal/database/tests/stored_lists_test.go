package databasetests

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/database"
)

func TestShouldSeparateListItemsWithOneSpace(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		items []string
		want  string
	}{
		{"should write nil", nil, "[]"},
		{"should write empty", []string{}, "[]"},
		{"should separate quoted items", []string{`C"#`, "ø"}, `["C\"#", "ø"]`},
		{"should escape controls", []string{"\"\\\n\r\t\b\f\x00\v\x1f"}, `["\"\\\n\r\t\b\f\u0000\u000b\u001f"]`},
		{"should preserve printable bytes", []string{"/<>&'ø\x7f\u2028\u2029\U0001f600"}, "[\"/<>&'ø\x7f\u2028\u2029\U0001f600\"]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := database.FormatList(tc.items); got != tc.want {
				t.Errorf("FormatList(%q) = %q, want %q", tc.items, got, tc.want)
			}
		})
	}
}

func TestShouldKeepRawItems(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, input string
		want        []string
	}{
		{"should preserve non-string spelling", ` ["a\n", 2.00e+3, true, null, { "x": "\uD800" }, [ 1 ]] `, []string{"a\n", "2.00e+3", "true", "null", `{ "x": "\uD800" }`, "[ 1 ]"}},
		{"should preserve large exponents", "[1e99999]", []string{"1e99999"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := database.ParseList(sql.NullString{String: tc.input, Valid: true})
			if !slices.Equal(got, tc.want) {
				t.Errorf("ParseList(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestShouldReturnEmptyForUnreadableLists(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		input sql.NullString
	}{
		{"should ignore SQL null", sql.NullString{String: `["x"]`}},
		{"should read empty array", sql.NullString{String: "[]", Valid: true}},
		{"should ignore JSON null", sql.NullString{String: "null", Valid: true}},
		{"should reject trailing bytes", sql.NullString{String: "[1]x", Valid: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := database.ParseList(tc.input); got == nil || len(got) != 0 {
				t.Errorf("ParseList(%+v) = %#v, want non-nil empty list", tc.input, got)
			}
		})
	}
}

func TestShouldDiscardListForBrokenSurrogates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, input string }{
		{"should discard earlier items", `[1,"\ud800"]`},
		{"should reject lone low surrogate", `["\uDC00"]`},
		{"should reject a high surrogate before a letter", `["\ud800\u0041"]`},
		{"should reject literal after high surrogate", `["\ud800x"]`},
		{"should reject two high surrogates", `["\ud800\ud800"]`},
		{"should reject a high surrogate before a newline", `["\ud800\n"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := database.ParseList(sql.NullString{String: tc.input, Valid: true})
			if got == nil || len(got) != 0 {
				t.Errorf("ParseList(%q) = %#v, want non-nil empty list", tc.input, got)
			}
		})
	}
}

func TestShouldDecodePairedEscapes(t *testing.T) {
	t.Parallel()
	const input = `["\uD83D\ude00","\\ud800","\ufffd"]`
	want := []string{"\U0001f600", `\ud800`, "\ufffd"}
	got := database.ParseList(sql.NullString{String: input, Valid: true})
	if !slices.Equal(got, want) {
		t.Errorf("ParseList(%q) = %q, want %q", input, got, want)
	}
}

func TestShouldCountContainersOutsideStrings(t *testing.T) {
	t.Parallel()
	const quoted = `"\"[{"`
	nested := func(item string) string {
		return strings.Repeat("[", 64) + item + strings.Repeat("]", 64)
	}
	siblings := slices.Repeat([]string{"[1]"}, 65)
	for _, tc := range []struct {
		name, input string
		want        []string
	}{
		{"should ignore quoted brackets", nested(quoted), []string{strings.Repeat("[", 63) + quoted + strings.Repeat("]", 63)}},
		{"should count nested object", nested(`{"a":0}`), []string{}},
		{"should return all sibling lists", "[" + strings.Join(siblings, ",") + "]", siblings},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input := tc.input
			got := database.ParseList(sql.NullString{String: input, Valid: true})
			if got == nil || !slices.Equal(got, tc.want) {
				t.Errorf("ParseList(%q) = %#v, want %#v", input, got, tc.want)
			}
		})
	}
}

func TestShouldSeparateQueryItemsWithoutSpaces(t *testing.T) {
	t.Parallel()

	empty := database.QueryList(nil)
	quoted := database.QueryList([]string{`C"#`, "ø"})

	if empty != "[]" {
		t.Errorf("QueryList(nil) = %q, want []", empty)
	}
	const want = `["C\"#","ø"]`
	if quoted != want {
		t.Errorf("QueryList with quoted items = %q, want %q", quoted, want)
	}
}
