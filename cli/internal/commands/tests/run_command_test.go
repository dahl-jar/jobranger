package commandstests

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dahl-jar/jobranger/cli/internal/commands"
	"github.com/dahl-jar/jobranger/cli/internal/logs"
	userfolders "github.com/dahl-jar/jobranger/cli/internal/user-folders"
)

const englishRoot = `Description:
  Finds job ads on FINN, NAV, LinkedIn and employer job boards that fit your profile.

Usage:
  jobranger [command] [options]

Options:
  -?, -h, --help  Show help and usage
  --version       Show the version

Commands:
  pair      Connect the website to this machine.
  init      Set up jobranger: model, profile, limits and delivery.
  run       Read the job sources, check new ads and send the results.
  devices   Show or remove paired browsers.
  unpair    Remove every paired browser.
  report    Show your open matches.
  logs      Show the log lines from the last run.
  config    Show or edit the config file.
  guidance  Show, edit or reset the matching guidance.
  about     Edit the text about you.
  context   Show your context documents.
`

const norwegianRoot = `Beskrivelse:
  Finner stillingsannonser på FINN, NAV, LinkedIn og arbeidsgiveres jobbsider som passer profilen din.

Bruk:
  jobranger [kommando] [valg]

Valg:
  -?, -h, --help  Vis hjelp og bruk
  --version       Vis versjonen

Kommandoer:
  pair      Koble nettsiden til denne maskinen.
  init      Sett opp jobranger: modell, profil, grenser og levering.
  run       Les jobbkildene, sjekk nye annonser og send resultatene.
  devices   Vis eller fjern tilkoblede nettlesere.
  unpair    Fjern alle tilkoblede nettlesere.
  report    Vis de åpne treffene dine.
  logs      Vis logglinjene fra siste kjøring.
  config    Vis eller endre oppsettsfilen.
  guidance  Vis, endre eller tilbakestill instruksene for vurderingen.
  about     Endre teksten om deg.
  context   Vis kontekstdokumentene dine.
`

const englishDevices = `Description:
  Show or remove paired browsers.

Usage:
  jobranger devices <command> [options]

Options:
  -?, -h, --help  Show help and usage

Commands:
  list    List paired browsers.
  revoke  Remove one paired browser.
`

const englishRevoke = `Description:
  Remove one paired browser.

Usage:
  jobranger devices revoke <id> [options]

Arguments:
  <id>  The browser's id, or the start of it.

Options:
  -?, -h, --help  Show help and usage
`

const norwegianRevoke = `Beskrivelse:
  Fjern én tilkoblet nettleser.

Bruk:
  jobranger devices revoke <id> [valg]

Argumenter:
  <id>  Nettleserens id, eller starten av den.

Valg:
  -?, -h, --help  Vis hjelp og bruk
`

const hint = "Run 'jobranger --help' for usage.\n"

var (
	missing      = record{"commands.configShow", "settings.read_failed", "config_missing"}
	invalid      = record{"commands.configShow", "settings.read_failed", "config_invalid"}
	outputFailed = record{"commands.configShow", "settings.read_failed", "output_failed"}
)

func TestShouldPrintHelpPages(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		language string
		args     []string
		page     string
	}{
		{"en", nil, englishRoot},
		{"en", []string{"-h"}, englishRoot},
		{"en", []string{"-hx"}, englishRoot},
		{"en", []string{"--help"}, englishRoot},
		{"en", []string{"devices", "--help"}, englishDevices},
		{"en", []string{"devices", "revoke", "--help"}, englishRevoke},
		{"nb", []string{"devices", "revoke", "--help"}, norwegianRevoke},
	} {
		t.Run(fmt.Sprintf("should show %s help for %q", tc.language, tc.args), func(t *testing.T) {
			t.Parallel()
			environment, _ := setup(t, tc.language)

			status := commands.Run(t.Context(), tc.args, environment)

			wantResult(t, environment, status, 0, tc.page, "")
		})
	}
}

func TestShouldReportArgumentErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ words, message string }{
		{"nope", "Unknown command or argument 'nope'.\n"},
		{"[suggest] con", "Unknown command or argument '[suggest]'.\nUnknown command or argument 'con'.\n"},
		{"jobranger --version", "Unknown command or argument 'jobranger'.\n"},
		{"devices", "The arguments are not valid.\n"},
		{"devices revoke", "The arguments are not valid.\n"},
		{"--help --version", "Invalid use of '--version'.\n"},
		{"devices --version", "Unknown command or argument '--version'.\nThe arguments are not valid.\n"},
		{"--version devices", "Invalid use of '--version'.\n"},
		{"\xff\xfe", "Unknown command or argument '\ufffd\ufffd'.\n"},
		{"--version devices revoke", "Invalid use of '--version'.\nThe arguments are not valid.\n"},
	} {
		t.Run("should reject "+tc.words, func(t *testing.T) {
			t.Parallel()
			environment, _ := setup(t, "en")

			status := commands.Run(t.Context(), strings.Fields(tc.words), environment)

			wantResult(t, environment, status, 2, "", tc.message+hint)
		})
	}
}

func TestShouldShowConfig(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, fixture, output string
		status                int
		entries               []record
	}{
		{"should print settings verbatim", "config.yaml", "", 0, nil},
		{"should suggest setup when missing", "", "No config yet. Set up with: jobranger init\n", 1, []record{missing}},
		{"should report unreadable folder", "folder", "config.yaml: could not be read\n", 1, []record{invalid}},
		{"should locate unterminated quote", "Broken/01-unterminated-quote.yaml", "config.yaml: is not valid YAML (line 6)\n", 1, []record{invalid}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			environment, root := setup(t, "en")
			source := installConfig(t, root, tc.fixture)
			expected := tc.output
			if tc.status == 0 {
				expected = "# " + filepath.Join(root, "c", "config.yaml") + "\n" + strings.TrimRight(source, "\n") + "\n"
			}

			status := commands.Run(t.Context(), []string{"config", "show"}, environment)

			wantResult(t, environment, status, tc.status, expected, "")
			wantLogs(t, root, tc.entries...)
		})
	}
}

func TestShouldPrintInvalidFolderBytesAsReplacements(t *testing.T) {
	t.Parallel()
	environment, root := setup(t, "en")
	source := installConfig(t, root, "config.yaml")
	dir := filepath.Join(root, "c\xff\xfe")
	if err := os.Rename(filepath.Join(root, "c"), dir); err != nil {
		if errors.Is(err, syscall.EILSEQ) || errors.Is(err, syscall.EINVAL) {
			t.Skipf("file system refused folder name: %v", err)
		}
		t.Fatal(err)
	}
	lookup := environment.Lookup
	environment.Lookup = func(name string) (string, bool) {
		if name == "JOBRANGER_CONFIG_DIR" {
			return dir, true
		}
		return lookup(name)
	}

	status := commands.Run(t.Context(), []string{"config", "show"}, environment)

	path := filepath.Join(root, "c\ufffd\ufffd", "config.yaml")
	wantResult(t, environment, status, 0, "# "+path+"\n"+strings.TrimRight(source, "\n")+"\n", "")
}

func TestShouldReportUnavailableCommands(t *testing.T) {
	t.Parallel()
	const english = "The Go CLI does not support this command yet.\n"
	for _, tc := range []struct{ language, words, message string }{
		{"nb", "pair", "Go-versjonen av jobranger støtter ikke denne kommandoen ennå.\n"},
		{"en", "pair", english},
		{"en", "devices list", english},
		{"en", "devices revoke a", english},
		{"en", "devices revoke -- --help", english},
		{"en", "config edit", english},
		{"en", "guidance show", english},
		{"en", "guidance edit", english},
		{"en", "guidance reset", english},
		{"en", "about edit", english},
		{"en", "context list", english},
	} {
		t.Run("should report unavailable "+tc.words+" in "+tc.language, func(t *testing.T) {
			t.Parallel()
			environment, _ := setup(t, tc.language)

			status := commands.Run(t.Context(), strings.Fields(tc.words), environment)

			wantResult(t, environment, status, 1, "", tc.message)
		})
	}
}

func TestShouldRejectExtraID(t *testing.T) {
	t.Parallel()
	environment, _ := setup(t, "en")

	status := commands.Run(t.Context(), []string{"devices", "revoke", "a", "b"}, environment)

	wantResult(t, environment, status, 2, "", "Unknown command or argument 'b'.\n"+hint)
}

func TestShouldUseConfiguredLanguage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		word           string
		status         int
		stdout, stderr string
	}{
		{"--help", 0, norwegianRoot, ""}, {"nope", 2, "", "Ukjent kommando eller argument 'nope'.\nKjør 'jobranger --help' for bruk.\n"},
	} {
		t.Run("should prefer Norwegian settings for "+tc.word, func(t *testing.T) {
			t.Parallel()
			environment, root := setup(t, "en")
			installConfig(t, root, "config.yaml")

			status := commands.Run(t.Context(), []string{tc.word}, environment)

			wantResult(t, environment, status, tc.status, tc.stdout, tc.stderr)
		})
	}
}

func TestShouldReportBuildVersion(t *testing.T) {
	t.Parallel()
	for _, option := range []string{"--version", "--version="} {
		t.Run("should print build version for "+option, func(t *testing.T) {
			t.Parallel()
			environment, _ := setup(t, "en")
			environment.Version = "2.4.6"

			status := commands.Run(t.Context(), []string{option}, environment)

			wantResult(t, environment, status, 0, "jobranger 2.4.6\n", "")
		})
	}
}

func TestShouldExitZeroOnClosedPipeOrFailOnFullDisk(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, words, fixture string
		cause                error
		status               int
		entries              []record
	}{
		{"should exit 0 on closed pipe for --help", "--help", "", syscall.EPIPE, 0, nil},
		{"should exit 0 on closed pipe for config show with missing settings", "config show", "", syscall.EPIPE, 0, nil},
		{"should exit 1 on full disk for --help", "--help", "", syscall.ENOSPC, 1, nil},
		{"should exit 1 on full disk for --version", "--version", "", syscall.ENOSPC, 1, nil},
		{"should exit 1 on full disk logging output failure for config show with valid settings", "config show", "config.yaml", syscall.ENOSPC, 1, []record{outputFailed}},
		{"should exit 1 on full disk logging output failure for config show with missing settings", "config show", "", syscall.ENOSPC, 1, []record{missing, outputFailed}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			environment, root := setup(t, "en")
			installConfig(t, root, tc.fixture)
			environment.Stdout = brokenOutput(t, tc.cause)

			status := commands.Run(t.Context(), strings.Fields(tc.words), environment)

			wantFailedOutput(t, environment, status, tc.status)
			wantLogs(t, root, tc.entries...)
		})
	}
}

func TestShouldStopBeforeLookup(t *testing.T) {
	t.Parallel()
	environment, root := setup(t, "en")
	calls := 0
	environment.Lookup = func(string) (string, bool) { calls++; return "", false }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	status := commands.Run(ctx, []string{"--help"}, environment)

	if calls != 0 {
		t.Errorf("lookups = %d, want 0", calls)
	}
	wantResult(t, environment, status, 1, "", "")
	wantLogs(t, root)
}

func TestShouldSilenceLibraryLogs(t *testing.T) {
	output := new(bytes.Buffer)
	original := log.Writer()
	log.SetOutput(output)
	t.Cleanup(func() { log.SetOutput(original) })
	environment, _ := setup(t, "en")

	status := commands.Run(t.Context(), []string{"--help"}, environment)
	log.Print("library message")

	wantResult(t, environment, status, 0, englishRoot, "")
	if output.Len() != 0 {
		t.Errorf("library log = %q, want empty", output)
	}
}

func TestShouldUseLocaleWithoutHome(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, words string
		status      int
		stdout      string
	}{
		{"should show Norwegian help", "--help", 0, norwegianRoot},
		{"should report access failure", "config show", 1, "Kan ikke lese en jobranger-fil. Sjekk tilgangene til mappen.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			environment, root := setup(t, "nb")
			environment.Lookup = func(name string) (string, bool) {
				if name == "LC_ALL" {
					return "nb", true
				}
				return "", false
			}
			environment.Now = func() time.Time { t.Fatal("unexpected log clock read"); return time.Time{} }

			status := commands.Run(t.Context(), strings.Fields(tc.words), environment)

			wantResult(t, environment, status, tc.status, tc.stdout, "")
			wantLogs(t, root)
		})
	}
}

func TestShouldPruneBeforeHelp(t *testing.T) {
	t.Parallel()
	environment, root := setup(t, "en")
	locations, err := userfolders.Resolve(environment.Lookup)
	if err != nil {
		t.Fatal(err)
	}
	old := environment.Now().AddDate(-10, 0, 0)
	writer := logs.New(locations.LogDir(), func() time.Time { return old })
	writer.SettingsReadFailed(logs.ConfigMissing)
	path := filepath.Join(locations.LogDir(), old.Format(time.DateOnly)+".jsonl")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}

	status := commands.Run(t.Context(), []string{"--help"}, environment)

	wantResult(t, environment, status, 0, englishRoot, "")
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("old log stat = %v, want absent", err)
	}
	wantLogs(t, root, record{Logger: "logs.removeOldDays", Event: "logs.pruned"})
}

func TestShouldUseLinkedHome(t *testing.T) {
	t.Parallel()
	environment, top := setup(t, "en")
	other := top + "/other"
	if err := os.MkdirAll(other+"/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other/sub", top+"/link"); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{"HOME": top + "/link/..", "LC_ALL": "en"}
	environment.Lookup = func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}
	const expired = "/.local/state/jobranger/logs/2026-12-13.jsonl"
	for path, content := range map[string]string{
		other + "/.config/jobranger/config.yaml": "language: nb\n",
		other + expired:                          "old",
		top + expired:                            "keep",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	status := commands.Run(t.Context(), []string{"--help"}, environment)

	wantResult(t, environment, status, 0, norwegianRoot, "")
	if _, err := os.Stat(other + expired); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("linked log stat = %v, want absent", err)
	}
	if content, err := os.ReadFile(top + expired); err != nil || string(content) != "keep" {
		t.Errorf("outer log = %q, %v, want keep", content, err)
	}
}
