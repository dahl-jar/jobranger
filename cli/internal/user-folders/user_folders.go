package userfolders

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	appName      = "jobranger"
	configRoot   = ".config"
	dataRoot     = ".local/share"
	stateRoot    = ".local/state"
	configName   = "config.yaml"
	databaseName = "jobranger.db"
	logName      = "logs"
)

type Folders struct{ Home, ConfigDir, DataDir, StateDir string }

func Resolve(lookup func(name string) (string, bool)) (Folders, error) {
	home, ok := lookup("HOME")
	if !ok || home == "" {
		return Folders{}, errors.New("home directory unknown, HOME is not set")
	}
	home, err := realFolder("HOME", home)
	if err != nil {
		return Folders{}, err
	}
	configDir, err := folder(lookup, "JOBRANGER_CONFIG_DIR", "XDG_CONFIG_HOME", home, configRoot)
	if err != nil {
		return Folders{}, err
	}
	dataDir, err := folder(lookup, "JOBRANGER_DATA_DIR", "XDG_DATA_HOME", home, dataRoot)
	if err != nil {
		return Folders{}, err
	}
	stateDir, err := folder(lookup, "JOBRANGER_STATE_DIR", "XDG_STATE_HOME", home, stateRoot)
	if err != nil {
		return Folders{}, err
	}
	return Folders{Home: home, ConfigDir: configDir, DataDir: dataDir, StateDir: stateDir}, nil
}

func folder(lookup func(string) (string, bool), product, xdg, home, fallback string) (string, error) {
	if path, ok := lookup(product); ok && path != "" {
		return filepath.Abs(path)
	}
	root, ok := lookup(xdg)
	root = strings.TrimSpace(root)
	if !ok || !filepath.IsAbs(root) {
		return childPath(childPath(home, fallback), appName), nil
	}
	root, err := realFolder(xdg, root)
	if err != nil {
		return "", err
	}
	return childPath(root, appName), nil
}

func realFolder(name, path string) (string, error) {
	parts := strings.Split(path, "/")
	if !slices.Contains(parts, "..") {
		return path, nil
	}
	dir := "/"
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		dir = cwd
	}
	for _, part := range parts {
		if part != ".." {
			dir = filepath.Join(dir, part)
			continue
		}
		resolved, err := filepath.EvalSymlinks(dir + "/.")
		switch {
		case err == nil:
			dir = filepath.Dir(resolved)
		case errors.Is(err, fs.ErrNotExist):
			dir = filepath.Dir(dir)
		default:
			return "", fmt.Errorf("%s: %w", name, err)
		}
	}
	return dir, nil
}

func childPath(dir, name string) string {
	return strings.TrimSuffix(dir, "/") + "/" + name
}

func (locations Folders) ConfigFile() string {
	return childPath(locations.ConfigDir, configName)
}

func (locations Folders) DatabaseFile() string {
	return childPath(locations.DataDir, databaseName)
}

func (locations Folders) LogDir() string {
	return childPath(locations.StateDir, logName)
}
