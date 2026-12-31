package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config is what config.json keeps in the app's user data directory: which
// LobeHub server the app signs in to.
type Config struct {
	// ServerURL is the normalized server URL: scheme and host, with no
	// trailing slash.
	ServerURL string `json:"serverUrl"`
}

// ConfigFileName is the settings file's name under the app's user data
// directory.
const ConfigFileName = "config.json"

// LoadConfig reads the config file at path. A missing file gives the default
// server URL. An unreadable or invalid file also gives the default, with the
// error reported.
func LoadConfig(path string) (Config, error) {
	cfg := Config{ServerURL: DefaultServerURL}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}
	var stored Config
	if err := json.Unmarshal(data, &stored); err != nil {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}
	if stored.ServerURL == "" {
		return cfg, nil
	}
	normalized, err := NormalizeServerURL(stored.ServerURL)
	if err != nil {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}
	cfg.ServerURL = normalized
	return cfg, nil
}

// SaveConfig writes cfg to path, replacing the file atomically.
func SaveConfig(path string, cfg Config) error {
	normalized, err := NormalizeServerURL(cfg.ServerURL)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(Config{ServerURL: normalized}, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(data, '\n'), 0o600)
}

// NormalizeServerURL returns the canonical form of raw: its scheme and host
// in lower case, with no path, query or trailing slash. A value with no
// scheme is taken as https.
func NormalizeServerURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("enter a server URL")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("enter a valid server URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("the server URL must start with https:// or http://")
	}
	host := strings.ToLower(u.Host)
	if host == "" {
		return "", errors.New("the server URL needs a host")
	}
	return scheme + "://" + host, nil
}

// writeFileAtomic writes data to a temporary file beside path and renames it
// into place, so a reader never sees a partial file.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() { _ = os.Remove(name) }
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(name, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
