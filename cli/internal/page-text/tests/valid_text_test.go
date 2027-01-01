package pagetexttests

import (
	"testing"

	pagetext "github.com/dahl-jar/jobranger/cli/internal/page-text"
)

func TestShouldDecodePageBytes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, input, want string }{
		{"should keep valid text with its mark", "\xef\xbb\xbf\xc3\xa5", "\uFEFFå"},
		{"should replace each broken sequence once", "\xe2\x82A\xff\x80\xe2\x82", "\uFFFDA\uFFFD\uFFFD\uFFFD"},
		{"should keep the mark before broken bytes", "\xef\xbb\xbf\xff", "\uFEFF\uFFFD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := pagetext.ValidText([]byte(tc.input))

			if got != tc.want {
				t.Errorf("ValidText(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
