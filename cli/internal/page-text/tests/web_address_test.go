package pagetexttests

import (
	"testing"

	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
)

func TestShouldCompareWebAddresses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, input, want string }{
		{"should match tracking links", "HTTPS://WWW.Example.TEST/job/1///?utm_source=feed&UtM_medium=x#a", "https://www.example.test/job/1"},
		{"should trim address edges", " https://X.test:443/Job%20A/ \n", "https://x.test:443/Job%20A"},
		{"should preserve empty query fields in order", "//X.test?&utm_x&ID=2&&id=1&", "://x.test?&ID=2&&id=1&"},
		{"should keep relative paths", "/Job/1/", ":///Job/1"},
		{"should ignore empty addresses", "/?utm_source=feed#jobs", ""},
		{"should keep a query alone", "?utm_a=1&ID=2", "?ID=2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := pagetext.ComparableURL(tc.input)

			if got != tc.want {
				t.Errorf("ComparableURL(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
