// Package autostart registers the app to start at login.
package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
	if strings.Contains(exe, "go-build") || strings.HasPrefix(exe, os.TempDir()) {
		return "", fmt.Errorf("refusing to register temporary binary %s; build and install it first", exe)
	}
	return exe, nil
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
