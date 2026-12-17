// Package config loads ~/.config/aisha/config.toml with env overrides.
package config

import (
	"bytes"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

// Config is the user configuration.
type Config struct {
	Fast    Fast    `toml:"fast"`
	Privacy Privacy `toml:"privacy"`
	Daemon  Daemon  `toml:"daemon"`
}

// Fast configures the single-call fast path.
type Fast struct {
	Provider string `toml:"provider"` // openai|ollama|openai-compatible
	Model    string `toml:"model"`
	BaseURL  string `toml:"base_url"`
	// CAFile is a PEM bundle of trusted roots. Bypasses the macOS verifier,
	// which rejects some internal CA certs (e.g. validity > 825 days).
	CAFile string `toml:"ca_file,omitempty"`
}

// Privacy controls what context is sent.
type Privacy struct {
	GitMetadata bool `toml:"git_metadata"`
	History     bool `toml:"history"`
}

// Daemon configures the background process.
type Daemon struct {
	IdleTimeout Duration `toml:"idle_timeout"`
}

// Duration is a TOML-friendly time.Duration ("30m").
type Duration struct{ time.Duration }

// UnmarshalText parses a duration string.
func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	d.Duration = v
	return err
}

// MarshalText formats a duration string.
func (d Duration) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// Provider defaults.
var Providers = map[string]Fast{
	"openai": {Provider: "openai", Model: "gpt-4.1-mini", BaseURL: "https://api.openai.com/v1"},
	"ollama": {Provider: "ollama", Model: "qwen2.5-coder", BaseURL: "http://localhost:11434/v1"},
}

// Default returns the built-in defaults.
func Default() Config {
	return Config{
		Fast:    Providers["openai"],
		Privacy: Privacy{GitMetadata: true, History: true},
		Daemon:  Daemon{IdleTimeout: Duration{30 * time.Minute}},
	}
}

// Load reads the config file (if any) and applies env overrides.
func Load() (Config, error) {
	c := Default()
	if _, err := toml.DecodeFile(File(), &c); err != nil && !os.IsNotExist(err) {
		return c, err
	}
	if v := os.Getenv("AISHA_BASE_URL"); v != "" {
		c.Fast.BaseURL = v
	}
	if v := os.Getenv("AISHA_CA_FILE"); v != "" {
		c.Fast.CAFile = v
	}
	if v := os.Getenv("AISHA_MODEL"); v != "" {
		c.Fast.Model = v
	}
	return c, nil
}

// Save writes the config file.
func Save(c Config) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(File(), buf.Bytes(), 0o600)
}

// Dir is the config directory.
func Dir() string { return xdg("XDG_CONFIG_HOME", ".config") }

// File is the config file path.
func File() string { return filepath.Join(Dir(), "config.toml") }

// DataDir holds persistent data (history).
func DataDir() string { return xdg("XDG_DATA_HOME", ".local/share") }

// CacheDir holds disposable state (logs, fallback socket).
func CacheDir() string { return xdg("XDG_CACHE_HOME", ".cache") }

// Socket is the daemon socket path.
func Socket() string {
	if v := os.Getenv("AISHA_SOCKET"); v != "" {
		return v
	}
	if v := os.Getenv("XDG_RUNTIME_DIR"); v != "" {
		return filepath.Join(v, "aisha.sock")
	}
	return filepath.Join(CacheDir(), "aisha.sock")
}

func xdg(env, fallback string) string {
	base := os.Getenv(env)
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, fallback)
	}
	return filepath.Join(base, "aisha")
}
