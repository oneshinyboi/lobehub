package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// TestServerURLNormalization covers the canonical scheme+host form.
func TestServerURLNormalization(t *testing.T) {
	valid := map[string]string{
		"https://app.lobehub.com":                   "https://app.lobehub.com",
		"https://app.lobehub.com/":                  "https://app.lobehub.com",
		"  https://Chat.Veryshiny.net/  ":           "https://chat.veryshiny.net",
		"chat.veryshiny.net":                        "https://chat.veryshiny.net",
		"http://localhost:3000/path?x=1#frag":       "http://localhost:3000",
		"https://user:secret@example.com/some/path": "https://example.com",
		"HTTPS://Example.COM:8443/":                 "https://example.com:8443",
	}
	for raw, want := range valid {
		got, err := NormalizeServerURL(raw)
		if err != nil {
			t.Errorf("NormalizeServerURL(%q) error: %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizeServerURL(%q) = %q, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{"", "   ", "ftp://example.com", "https://", "https://exa mple.com", "https:///path"} {
		if got, err := NormalizeServerURL(raw); err == nil {
			t.Errorf("NormalizeServerURL(%q) = %q, want an error", raw, got)
		}
	}
}

// TestConfigPersistence checks config.json: missing means the default server,
// SaveConfig writes normalised JSON atomically, and a broken file falls back
// to the default with an error.
func TestConfigPersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ConfigFileName)

	cfg, err := LoadConfig(path)
	if err != nil || cfg.ServerURL != DefaultServerURL {
		t.Fatalf("LoadConfig missing = %+v, %v; want the default server", cfg, err)
	}
	if err := SaveConfig(path, Config{ServerURL: "https://chat.example.com/"}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("config.json mode = %o, want 600", perm)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stored Config
	if err := json.Unmarshal(data, &stored); err != nil || stored.ServerURL != "https://chat.example.com" {
		t.Errorf("config.json = %s (%v), want https://chat.example.com", data, err)
	}
	cfg, err = LoadConfig(path)
	if err != nil || cfg.ServerURL != "https://chat.example.com" {
		t.Errorf("LoadConfig = %+v, %v", cfg, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("a temporary file was left behind: %s", e.Name())
		}
	}

	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadConfig(path)
	if err == nil {
		t.Error("LoadConfig of a broken file reported no error")
	}
	if cfg.ServerURL != DefaultServerURL {
		t.Errorf("broken config = %+v, want the default server", cfg)
	}
}

// TestSecretsStore checks the mygo.Secrets-backed store on MyGo's fake
// credential store: save, load, expiry, clear, and no secret at all.
func TestSecretsStore(t *testing.T) {
	t.Cleanup(func() { _ = Secrets{}.Clear() })
	_ = Secrets{}.Clear()

	store := Secrets{}
	if tokens, err := store.Load(); err != nil || tokens != (Tokens{}) {
		t.Fatalf("Load with nothing stored = %+v, %v; want zero, nil", tokens, err)
	}
	expires := time.Unix(1_700_003_600, 0).UTC()
	if err := store.Save(Tokens{AccessToken: "the-access", RefreshToken: "the-refresh", ExpiresAt: expires}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if v, err := mygo.Secrets.Get(KeyAccessToken); err != nil || string(v) != "the-access" {
		t.Errorf("stored access token = %q, %v", v, err)
	}
	if v, err := mygo.Secrets.Get(KeyRefreshToken); err != nil || string(v) != "the-refresh" {
		t.Errorf("stored refresh token = %q, %v", v, err)
	}
	tokens, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if tokens.AccessToken != "the-access" || tokens.RefreshToken != "the-refresh" || !tokens.ExpiresAt.Equal(expires) {
		t.Errorf("Load = %+v, want the stored tokens and expiry", tokens)
	}

	// A service reading this store is signed in on start.
	svc := New(Options{ConfigPath: filepath.Join(t.TempDir(), ConfigFileName), Store: store, Getenv: func(string) string { return "" }})
	defer svc.Close()
	svc.Load()
	if st := svc.State(); st.Phase != SignedIn {
		t.Errorf("state = %+v, want signed in from the OS credential store", st)
	}

	// No expiry is stored as none.
	if err := store.Save(Tokens{AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatalf("Save without expiry: %v", err)
	}
	if tokens, _ := store.Load(); !tokens.ExpiresAt.IsZero() {
		t.Errorf("ExpiresAt = %v, want zero", tokens.ExpiresAt)
	}

	if err := store.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if _, err := mygo.Secrets.Get(KeyAccessToken); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Errorf("access token after Clear: %v, want ErrSecretNotFound", err)
	}
	if _, err := mygo.Secrets.Get(KeyRefreshToken); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Errorf("refresh token after Clear: %v, want ErrSecretNotFound", err)
	}
	if _, err := mygo.Secrets.Get(KeyExpiresAt); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Errorf("expiry after Clear: %v, want ErrSecretNotFound", err)
	}
	if tokens, err := store.Load(); err != nil || tokens != (Tokens{}) {
		t.Errorf("Load after Clear = %+v, %v; want zero, nil", tokens, err)
	}
}

// TestSecretsStoreErrors checks that a credential-store error reaches the
// user inline rather than falling back to a file.
func TestSecretsStoreErrorInline(t *testing.T) {
	store := &memStore{loadErr: errors.New("keyring locked")}
	svc := New(Options{ConfigPath: filepath.Join(t.TempDir(), ConfigFileName), Store: store, Getenv: func(string) string { return "" }})
	defer svc.Close()
	svc.Load()
	st := svc.State()
	if st.Phase != SignedOut {
		t.Errorf("state = %+v, want signed out", st)
	}
	if !strings.Contains(st.Error, "keyring locked") {
		t.Errorf("error = %q, want the credential-store error", st.Error)
	}
}
