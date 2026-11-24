package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestLoadMissingWritesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.yaml")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("got %+v, want defaults", cfg)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, Default()) {
		t.Fatalf("round trip mismatch: %+v", again)
	}
}

func TestLoadPartialKeepsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	os.WriteFile(path, []byte("check_interval: 5m\nremind_interval: never\norgs: [primait]\n"), 0o644)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CheckInterval != Duration(5*time.Minute) || cfg.RemindInterval != 0 {
		t.Fatalf("durations not parsed: %+v", cfg)
	}
	if !cfg.SkipDrafts || len(cfg.ExcludeAuthors) != 1 || cfg.Orgs[0] != "primait" {
		t.Fatalf("defaults lost or orgs wrong: %+v", cfg)
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	for name, content := range map[string]string{
		"bad duration": "check_interval: soon\n",
		"too frequent": "check_interval: 10s\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			os.WriteFile(path, []byte(content), 0o644)
			if _, err := Load(path); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestDurationString(t *testing.T) {
	cases := map[Duration]string{
		0:                          "never",
		Duration(90 * time.Second): "1m30s",
		Duration(30 * time.Minute): "30m",
		Duration(2 * time.Hour):    "2h",
	}
	for d, want := range cases {
		if got := d.String(); got != want {
			t.Errorf("%v: got %q want %q", time.Duration(d), got, want)
		}
	}
}
