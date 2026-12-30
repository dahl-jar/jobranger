package userfolderstests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	userfolders "github.com/dahl-jar/jobranger/cli/internal/user-folders"
)

type environment map[string]string

func (values environment) lookup(name string) (string, bool) {
	value, ok := values[name]
	return value, ok
}

func TestShouldPreferProductFolders(t *testing.T) {
	t.Parallel()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	values := environment{
		"HOME":                 "/home/test",
		"JOBRANGER_CONFIG_DIR": "settings", "JOBRANGER_DATA_DIR": "files", "JOBRANGER_STATE_DIR": "state",
		"XDG_CONFIG_HOME": "/config", "XDG_DATA_HOME": "/data", "XDG_STATE_HOME": "/state",
	}

	got, err := userfolders.Resolve(values.lookup)
	if err != nil {
		t.Fatal(err)
	}

	want := userfolders.Folders{Home: "/home/test", ConfigDir: filepath.Join(cwd, "settings"), DataDir: filepath.Join(cwd, "files"), StateDir: filepath.Join(cwd, "state")}
	if got != want {
		t.Errorf("Resolve() = %+v, want %+v", got, want)
	}
}

func TestShouldIgnoreRelativeXDGPaths(t *testing.T) {
	t.Parallel()
	values := environment{
		"HOME":                 "/home/./test",
		"JOBRANGER_CONFIG_DIR": "", "JOBRANGER_DATA_DIR": "", "JOBRANGER_STATE_DIR": "",
		"XDG_CONFIG_HOME": "config", "XDG_DATA_HOME": "  /shared/../data/  ", "XDG_STATE_HOME": "state",
	}

	got, err := userfolders.Resolve(values.lookup)
	if err != nil {
		t.Fatal(err)
	}

	if got.Home != "/home/./test" || got.DataDir != "/data/jobranger" {
		t.Errorf("unexpected home or data folder: %+v", got)
	}
	if path := got.ConfigFile(); path != "/home/./test/.config/jobranger/config.yaml" {
		t.Errorf("ConfigFile() = %q, want settings under .config", path)
	}
	if path := got.DatabaseFile(); path != "/data/jobranger/jobranger.db" {
		t.Errorf("DatabaseFile() = %q, want database under XDG data folder", path)
	}
	if path := got.LogDir(); path != "/home/./test/.local/state/jobranger/logs" {
		t.Errorf("LogDir() = %q, want logs under .local/state", path)
	}
}

func TestShouldRejectEmptyHome(t *testing.T) {
	t.Parallel()
	values := environment{"HOME": ""}

	_, err := userfolders.Resolve(values.lookup)

	if err == nil || err.Error() != "home directory unknown, HOME is not set" {
		t.Errorf("empty HOME: got %v, want missing HOME error", err)
	}
}

func TestShouldResolveParentFolders(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	if err := os.MkdirAll(top+"/other/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other/sub", top+"/link"); err != nil {
		t.Fatal(err)
	}
	realTop, err := filepath.EvalSymlinks(top)
	if err != nil {
		t.Fatal(err)
	}
	other := realTop + "/other"
	for _, tc := range []struct {
		values environment
		want   userfolders.Folders
	}{
		{environment{"HOME": top + "/link/.."}, userfolders.Folders{
			Home: other, ConfigDir: other + "/.config/jobranger",
			DataDir: other + "/.local/share/jobranger", StateDir: other + "/.local/state/jobranger",
		}},
		{environment{
			"HOME": "home//./user", "XDG_CONFIG_HOME": top + "/missing/..",
			"XDG_DATA_HOME": top + "/link/../../data", "XDG_STATE_HOME": top + "/logs..old",
		}, userfolders.Folders{
			Home: "home//./user", ConfigDir: top + "/jobranger",
			DataDir: realTop + "/data/jobranger", StateDir: top + "/logs..old/jobranger",
		}},
	} {
		got, err := userfolders.Resolve(tc.values.lookup)
		if err != nil {
			t.Fatal(err)
		}

		if got != tc.want {
			t.Errorf("Resolve(%v) = %+v, want %+v", tc.values, got, tc.want)
		}
	}
}

func TestShouldResolveRelativeHome(t *testing.T) {
	t.Chdir(t.TempDir())
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	values := environment{"HOME": "missing/../home"}

	got, err := userfolders.Resolve(values.lookup)

	if err != nil || got.Home != cwd+"/home" {
		t.Errorf("HOME = %q, %v, want %s/home", got.Home, err, cwd)
	}
}

func TestShouldRejectLinkLoop(t *testing.T) {
	t.Parallel()
	link := t.TempDir() + "/loop"
	if err := os.Symlink(link, link); err != nil {
		t.Fatal(err)
	}
	values := environment{"HOME": "/home", "XDG_STATE_HOME": link + "/.."}

	_, err := userfolders.Resolve(values.lookup)

	if err == nil || !strings.Contains(err.Error(), "XDG_STATE_HOME") {
		t.Errorf("link loop: got %v, want XDG_STATE_HOME error", err)
	}
}
