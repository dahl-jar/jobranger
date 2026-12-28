package displaytexttests

import (
	"testing"

	displaytext "github.com/dahl-jar/jobranger/cli/internal/display-text"
)

func TestShouldChooseLanguage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, configured string
		environment      map[string]string
		want             displaytext.Language
	}{
		{"should prefer configured English over Norwegian", "en", map[string]string{"LC_ALL": "nb"}, "en"},
		{"should prefer configured Norwegian over English", "nb", map[string]string{"LC_ALL": "en"}, "nb"},
		{"should use locale for uppercase NB", "NB", map[string]string{"LC_ALL": "en"}, "en"},
		{"should prefer LC_ALL over LANG", "", map[string]string{"LC_ALL": "C", "LANG": "nb"}, "en"},
		{"should use NO_NO when LC_ALL is empty", "", map[string]string{"LC_ALL": "", "LANG": "NO_NO"}, "nb"},
		{"should use Norwegian for nn-NO", "", map[string]string{"LC_ALL": "nn-NO"}, "nb"},
		{"should use Norwegian for nb.UTF-8", "", map[string]string{"LC_ALL": "nb.UTF-8"}, "nb"},
		{"should use Norwegian for no@x", "", map[string]string{"LANG": "no@x"}, "nb"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			lookup := func(name string) (string, bool) {
				value, ok := tc.environment[name]
				return value, ok
			}

			got := displaytext.Choose(tc.configured, lookup)

			if got != tc.want {
				t.Errorf("Choose(%q, %v) = %q, want %q", tc.configured, tc.environment, got, tc.want)
			}
		})
	}
}
