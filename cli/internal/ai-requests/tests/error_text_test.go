package airequeststests

import (
	"strconv"
	"strings"
	"testing"

	airequests "github.com/dahl-jar/jobranger/cli/internal/ai-requests"
)

const (
	detailLimit = 300
	sampleKey   = "sk-test-ABCDEFGHIJ"
)

func TestShouldRequireAStringMessage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, body, key, want string }{
		{"should read root", `{"message":"x"}`, sampleKey, "x"},
		{"should prefer nested message", `{"message":"x","error":{"message":"y"}}`, sampleKey, "y"},
		{"should reject null error", `{"error":null,"message":"x"}`, sampleKey, ""},
		{"should reject string error", `{"error":"y","message":"x"}`, sampleKey, ""},
		{"should match case", `{"Message":"x"}`, sampleKey, ""},
		{"should reject number", `{"message":1}`, sampleKey, ""},
		{"should reject array", "[]", sampleKey, ""},
		{"should reject trailing text", `{"message":"x"}!`, sampleKey, ""},
		{"should reject invalid UTF8", `{"message":"` + "\xff" + `"}`, sampleKey, ""},
		{"should accept exclamation in key", `{"message":"x"}`, "key!", "x"},
		{"should accept tilde in key", `{"message":"x"}`, "key~", "x"},
		{"should refuse leading space in key", `{"message":"x"}`, " key", ""},
		{"should refuse spaced key", `{"message":"x"}`, "bad key", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := []byte(tc.body)

			got := airequests.Detail(body, tc.key)

			if got != tc.want {
				t.Errorf("detail = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShouldHideMatchingFragments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, message, want string }{
		{"should hide key", "key sk-test-abcdefghij", ""},
		{"should ignore case", "ST-abcdefghij", ""},
		{"should scan past cut", strings.Repeat("a", detailLimit+1) + "t-ABCDEFGHIJ", ""},
		{"should strip format before matching", "t-ABCDE\u200bFGHIJ", ""},
		{"should keep short run", "-ABCDEFGHIJ", "-ABCDEFGHIJ"},
		{"should break on space", "t-ABCDE FGHIJ", "t-ABCDE FGHIJ"},
		{"should leave escapes", "t%2DABCDEFGHIJ", "t%2DABCDEFGHIJ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := []byte(`{"message":` + strconv.Quote(tc.message) + `}`)

			got := airequests.Detail(body, sampleKey)

			if got != tc.want {
				t.Errorf("detail = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShouldKeepPrintableRunes(t *testing.T) {
	t.Parallel()
	full := strings.Repeat("a", detailLimit)
	for _, tc := range []struct{ name, body, want string }{
		{"should filter controls", `{"message":"  bad\u001b[31m\n\t request\u0007\u202e\ue000\u00a0here "}`, "bad[31m request here"},
		{"should skip blank", `{"message":"\t"}`, ""},
		{"should split on line separator", `{"message":"one\u2028two"}`, "one two"},
		{"should omit space after limit", `{"message":"` + full + ` more"}`, full},
		{"should count runes", `{"message":"` + strings.Repeat("\U0001f600", detailLimit+1) + `"}`, strings.Repeat("\U0001f600", detailLimit)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := []byte(tc.body)

			got := airequests.Detail(body, sampleKey)

			if got != tc.want {
				t.Errorf("detail = %q, want %q", got, tc.want)
			}
		})
	}
}
