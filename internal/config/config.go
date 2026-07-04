package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"github.com/carloslimasis/grimoire/internal/secret"
)

type Config struct {
	Formats              []string           `toml:"formats"`
	LibraryDir           string             `toml:"library_dir"`
	DelayBetweenRequests int                `toml:"delay_between_requests_seconds"`
	EditionDetection     bool               `toml:"edition_detection"`
	UpdatePolicy         string             `toml:"update_policy"`
	Notifications        NotificationConfig `toml:"notifications"`
	RAG                  RAGConfig          `toml:"rag"`
}

// RAGConfig holds settings for the local semantic-search / question-answering
// feature (`grimoire index` / `search` / `ask`). Everything runs against a
// local Ollama server, so there are no secrets here — the whole block lives in
// config.toml, not the keychain. Empty fields fall back to the defaults filled
// in by Load.
type RAGConfig struct {
	OllamaURL  string `toml:"ollama_url"`  // local Ollama endpoint (default http://localhost:11434)
	EmbedModel string `toml:"embed_model"` // embedding model (default nomic-embed-text)
	GenModel   string `toml:"gen_model"`   // generation model for `ask` (default llama3.2)
	IndexDir   string `toml:"index_dir"`   // where the vector index lives (default {config dir}/index)
	TopK       int    `toml:"top_k"`       // number of chunks retrieved per query (default 6)
}

// Update Policy values decide what Sync does when it finds a newer Edition of a
// book already present in the Local Library. See CONTEXT.md "Update Policy".
const (
	PolicyOverwrite  = "overwrite"   // replace the local file atomically (default)
	PolicyReportOnly = "report-only" // leave the file; just report it
	PolicyKeepBoth   = "keep-both"   // archive the old file with a date suffix
)

// NotificationConfig holds the (optional) target a sync run sends its
// one-line summary to. Empty Channel disables notifications entirely —
// it is the default and the silent no-op path. The URL format is
// channel-specific; v1 only knows ntfy.sh, where the URL is the full
// topic endpoint (e.g., "https://ntfy.sh/your-topic"). The channel is
// addressed by URL rather than a typed enum so a future Pushover /
// Telegram / mailto backend can be added without touching this struct.
type NotificationConfig struct {
	Channel string `toml:"channel"`
}

type Credentials struct {
	Manning      PlatformCredentials     `toml:"manning"`
	Pragprog     PlatformCredentials     `toml:"pragprog"`
	CasaDoCodigo CasaDoCodigoCredentials `toml:"casa_do_codigo"`
	HumbleBundle HumbleCredentials       `toml:"humble_bundle"`
	Leanpub      LeanpubCredentials      `toml:"leanpub"`
}

type PlatformCredentials struct {
	Email    string `toml:"email"`
	Password string `toml:"password"`
}

// CasaDoCodigoCredentials uses an order number as the password (first purchase
// order number is the default; can be changed on the library portal).
type CasaDoCodigoCredentials struct {
	Email       string `toml:"email"`
	OrderNumber string `toml:"order_number"`
}

// HumbleCredentials holds the session cookie copied from a browser and the
// per-bundle order keys. Humble Bundle's API requires the _simpleauth_sess
// cookie; grimoire reads it from the browser instead of automating login,
// because Humble's anti-bot stack makes scripted login brittle.
type HumbleCredentials struct {
	OrderKeys     []string `toml:"order_keys"`
	SessionCookie string   `toml:"session_cookie"`
}

// LeanpubCredentials holds a raw cookie header string copied from the user's
// authenticated browser session at leanpub.com — of the form
// "name1=value1; name2=value2; ...". The cookie-paste model is used because
// Leanpub's sign-in form is reCAPTCHA-protected and its API is author-only.
type LeanpubCredentials struct {
	Cookie string `toml:"cookie"`
}

// secretField describes one sensitive credential field: where to read/write it
// in the Credentials struct and what account name to use in the OS keychain.
type secretField struct {
	account string
	get     func(*Credentials) string
	set     func(*Credentials, string)
}

// secretStore is the indirection between LoadCredentials/SaveCredentials and
// the OS keychain. It is a package-level var so tests can swap in an
// in-memory implementation; production code never mutates it.
var secretStore secret.Store = secret.OSStore{}

// secretFields enumerates every sensitive value that should live in the
// keychain rather than credentials.toml. Order doesn't matter.
var secretFields = []secretField{
	{
		account: "manning.password",
		get:     func(c *Credentials) string { return c.Manning.Password },
		set:     func(c *Credentials, v string) { c.Manning.Password = v },
	},
	{
		account: "pragprog.password",
		get:     func(c *Credentials) string { return c.Pragprog.Password },
		set:     func(c *Credentials, v string) { c.Pragprog.Password = v },
	},
	{
		account: "casa_do_codigo.order_number",
		get:     func(c *Credentials) string { return c.CasaDoCodigo.OrderNumber },
		set:     func(c *Credentials, v string) { c.CasaDoCodigo.OrderNumber = v },
	},
	{
		account: "humble_bundle.session_cookie",
		get:     func(c *Credentials) string { return c.HumbleBundle.SessionCookie },
		set:     func(c *Credentials, v string) { c.HumbleBundle.SessionCookie = v },
	},
	{
		account: "leanpub.cookie",
		get:     func(c *Credentials) string { return c.Leanpub.Cookie },
		set:     func(c *Credentials, v string) { c.Leanpub.Cookie = v },
	},
}

// Dir returns the grimoire config directory, resolving to the OS-appropriate
// location:
//   - Linux:   ~/.config/grimoire
//   - macOS:   ~/Library/Application Support/grimoire
//   - Windows: %APPDATA%\grimoire
//
// If both os.UserConfigDir and os.UserHomeDir fail (extremely rare — neither
// HOME/USERPROFILE nor APPDATA set), falls back to a relative path in the cwd.
func Dir() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "grimoire")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "grimoire")
	}
	return ".grimoire"
}

// defaultLibraryDir returns the OS-appropriate default for where books land.
// We use ~/Books/grimoire on every platform; on Windows that becomes
// C:\Users\<user>\Books\grimoire.
func defaultLibraryDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Books", "grimoire")
	}
	return "grimoire-books"
}

func Load() (*Config, error) {
	path := filepath.Join(Dir(), "config.toml")
	cfg := &Config{
		Formats:              []string{"epub", "pdf"},
		LibraryDir:           defaultLibraryDir(),
		DelayBetweenRequests: 2,
		UpdatePolicy:         PolicyOverwrite,
		RAG: RAGConfig{
			OllamaURL:  "http://localhost:11434",
			EmbedModel: "nomic-embed-text",
			GenModel:   "llama3.2",
			IndexDir:   filepath.Join(Dir(), "index"),
			TopK:       6,
		},
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return cfg, nil
	}
	if _, err := toml.DecodeFile(path, cfg); err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	cfg.backfillRAGDefaults()
	return cfg, nil
}

// backfillRAGDefaults fills any [rag] field the user's config.toml left blank,
// so a partial block (e.g. only gen_model set) still yields a working setup.
func (c *Config) backfillRAGDefaults() {
	if c.RAG.OllamaURL == "" {
		c.RAG.OllamaURL = "http://localhost:11434"
	}
	if c.RAG.EmbedModel == "" {
		c.RAG.EmbedModel = "nomic-embed-text"
	}
	if c.RAG.GenModel == "" {
		c.RAG.GenModel = "llama3.2"
	}
	if c.RAG.IndexDir == "" {
		c.RAG.IndexDir = filepath.Join(Dir(), "index")
	}
	if c.RAG.TopK <= 0 {
		c.RAG.TopK = 6
	}
}

// LoadCredentials reads non-sensitive fields from credentials.toml and
// overlays any sensitive fields found in the OS keychain. Missing keychain
// entries leave the toml value in place (legacy / fallback path).
func LoadCredentials() (*Credentials, error) {
	path := filepath.Join(Dir(), "credentials.toml")
	creds := &Credentials{}
	if _, err := os.Stat(path); err == nil {
		if _, err := toml.DecodeFile(path, creds); err != nil {
			return nil, fmt.Errorf("reading credentials: %w", err)
		}
	}

	for _, f := range secretFields {
		v, err := secretStore.Get(f.account)
		if err == nil {
			f.set(creds, v)
		}
		// ErrNotFound and ErrUnavailable both fall through to whatever was
		// in toml; no error is propagated because keychain is best-effort.
	}
	return creds, nil
}

// SaveCredentials writes sensitive fields to the OS keychain and the rest to
// credentials.toml. If the keychain is unavailable, the sensitive fields are
// left in the toml file as a fallback and the returned slice lists the
// platforms whose secrets ended up on disk so callers can warn the user.
func SaveCredentials(creds *Credentials) (fallbackToFile []string, err error) {
	toFile := *creds

	for _, f := range secretFields {
		val := f.get(creds)
		if val == "" {
			// Empty means "no credential" — clear any stale keychain entry.
			_ = secretStore.Delete(f.account)
			continue
		}
		if setErr := secretStore.Set(f.account, val); setErr != nil {
			if errors.Is(setErr, secret.ErrUnavailable) {
				fallbackToFile = append(fallbackToFile, f.account)
				continue // leave value in toFile so it lands in the toml file
			}
			return nil, fmt.Errorf("saving %s to keychain: %w", f.account, setErr)
		}
		f.set(&toFile, "") // keychain has it; keep it out of the file
	}

	if err := writeCredentialsFile(&toFile); err != nil {
		return nil, err
	}
	return fallbackToFile, nil
}

func writeCredentialsFile(creds *Credentials) error {
	dir := Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}
	path := filepath.Join(dir, "credentials.toml")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("opening credentials file: %w", err)
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(creds)
}

func SaveConfig(cfg *Config) error {
	dir := Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}
	path := filepath.Join(dir, "config.toml")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("opening config file: %w", err)
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(cfg)
}
