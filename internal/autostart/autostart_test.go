package autostart

import (
	"errors"
	"testing"
)

func TestStablePath(t *testing.T) {
	profile := func(string) (string, error) { return "/home/u/.nix-profile/bin/review_requested_reminder", nil }
	storeOnly := func(string) (string, error) { return "/nix/store/abc-rrr/bin/review_requested_reminder", nil }
	missing := func(string) (string, error) { return "", errors.New("not found") }

	cases := []struct {
		name, exe string
		look      func(string) (string, error)
		want      string
		wantErr   bool
	}{
		{"regular binary", "/home/u/.local/bin/review_requested_reminder", missing, "/home/u/.local/bin/review_requested_reminder", false},
		{"go run", "/tmp/go-build123/exe/main", profile, "", true},
		{"nix store uses profile", "/nix/store/abc-rrr/bin/.review_requested_reminder-wrapped", profile, "/home/u/.nix-profile/bin/review_requested_reminder", false},
		{"nix store not on path", "/nix/store/abc-rrr/bin/.review_requested_reminder-wrapped", missing, "", true},
		{"nix store only on path", "/nix/store/abc-rrr/bin/.review_requested_reminder-wrapped", storeOnly, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := stablePath(c.exe, c.look)
			if (err != nil) != c.wantErr || got != c.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}
