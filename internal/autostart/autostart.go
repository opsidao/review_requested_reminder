// Package autostart registers the app to start at login.
package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const binaryName = "review_requested_reminder"

// Executable returns the resolved path of the running binary and refuses
// temporary build locations (e.g. `go run`), which would vanish.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	return stablePath(exe, exec.LookPath)
}

// stablePath avoids registering paths that disappear: temporary `go run`
// builds, and Nix store paths, which change on every upgrade and get garbage
// collected. For the latter the profile entry on PATH (e.g.
// ~/.nix-profile/bin) is used instead.
func stablePath(exe string, lookPath func(string) (string, error)) (string, error) {
	if strings.Contains(exe, "go-build") || strings.HasPrefix(exe, os.TempDir()) {
		return "", fmt.Errorf("refusing to register temporary binary %s; build and install it first", exe)
	}
	if !strings.HasPrefix(exe, "/nix/store/") {
		return exe, nil
	}
	onPath, err := lookPath(binaryName)
	if err != nil || strings.HasPrefix(onPath, "/nix/store/") {
		return "", fmt.Errorf("%s is a Nix store path; install it into a profile (e.g. `nix profile install`) so %s is on PATH, then rerun install", exe, binaryName)
	}
	return onPath, nil
}

// Install registers the binary to start at login and returns a description.
func Install() (string, error) {
	exe, err := Executable()
	if err != nil {
		return "", err
	}
	return install(exe)
}

func Uninstall() (string, error) { return uninstall() }
