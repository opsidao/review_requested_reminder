// Package config loads and persists the user configuration.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/opsidao/review_requested_reminder/internal/ghprs"
)

const AppName = "review_requested_reminder"

// MinCheckInterval protects the GitHub search API from being hammered.
const MinCheckInterval = time.Minute

// Duration is a time.Duration that (un)marshals as a human string ("15m",
// "1h"). Zero is represented as "never".
type Duration time.Duration

func (d Duration) String() string {
	td := time.Duration(d)
	switch {
	case td <= 0:
		return "never"
	case td%time.Hour == 0:
		return fmt.Sprintf("%dh", td/time.Hour)
	case td%time.Minute == 0:
		return fmt.Sprintf("%dm", td/time.Minute)
	default:
		return td.String()
	}
}

func ParseDuration(s string) (Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "never" || s == "0" {
		return 0, nil
	}
	td, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	if td < 0 {
		return 0, fmt.Errorf("negative duration %q", s)
	}
	return Duration(td), nil
}

func (d Duration) MarshalYAML() (any, error) { return d.String(), nil }

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	var s string
	if err := node.Decode(&s); err != nil {
		return err
	}
	parsed, err := ParseDuration(s)
	if err != nil {
		return fmt.Errorf("line %d: %w", node.Line, err)
	}
	*d = parsed
	return nil
}

type Config struct {
	// How often GitHub is polled.
	CheckInterval Duration `yaml:"check_interval"`
	// How long to wait before re-notifying about a PR still pending; "never"
	// notifies only once.
	RemindInterval Duration `yaml:"remind_interval"`
	// Also include review requests made to teams you belong to.
	IncludeTeamRequests bool `yaml:"include_team_requests"`
	SkipDrafts          bool `yaml:"skip_drafts"`
	// PR author logins to ignore (case-insensitive).
	ExcludeAuthors []string `yaml:"exclude_authors"`
	// Restrict to these repository owners/orgs. Empty means all.
	Orgs []string `yaml:"orgs"`
}

func Default() Config {
	return Config{
		CheckInterval:  Duration(15 * time.Minute),
		RemindInterval: Duration(time.Hour),
		SkipDrafts:     true,
		ExcludeAuthors: []string{"dependabot[bot]"},
		Orgs:           []string{},
	}
}

func (c Config) Query() ghprs.Query {
	return ghprs.Query{IncludeTeams: c.IncludeTeamRequests, SkipDrafts: c.SkipDrafts, Orgs: c.Orgs}
}

// SearchURL links to github.com showing the same PRs the app considers pending.
func (c Config) SearchURL() string { return ghprs.SearchURL(c.Query(), c.ExcludeAuthors) }

func (c Config) Validate() error {
	if time.Duration(c.CheckInterval) < MinCheckInterval {
		return fmt.Errorf("check_interval must be at least %s", Duration(MinCheckInterval))
	}
	return nil
}

// Dir returns $XDG_CONFIG_HOME/review_requested_reminder, defaulting to
// ~/.config on every platform (including macOS).
func Dir() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, AppName), nil
}

func Path(dir string) string { return filepath.Join(dir, "config.yaml") }

// LogPath is the application log file inside dir.
func LogPath(dir string) string { return filepath.Join(dir, "app.log") }

// Load reads the config at path. A missing file yields (and writes) the
// defaults. Missing keys keep their default values.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, Save(path, cfg)
	}
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Default(), fmt.Errorf("parsing %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

const header = `# review_requested_reminder configuration.
# Durations use Go syntax (e.g. 5m, 1h). remind_interval may be "never".
# This file is rewritten when settings are changed from the tray menu.
`

func Save(path string, cfg Config) error {
	var buf bytes.Buffer
	buf.WriteString(header)
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	return WriteFileAtomic(path, buf.Bytes())
}

// WriteFileAtomic writes via a temp file + rename so readers never observe a
// partially written file.
func WriteFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
