// Package platform holds small OS integration helpers.
package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// AugmentPath appends common binary locations to PATH. Processes launched by
// launchd or a desktop session's autostart often get a minimal PATH that
// misses Homebrew/Linuxbrew, where gh and terminal-notifier usually live.
func AugmentPath() {
	home, _ := os.UserHomeDir()
	extra := []string{
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/home/linuxbrew/.linuxbrew/bin",
		"/snap/bin",
		filepath.Join(home, ".nix-profile", "bin"),
		"/etc/profiles/per-user/" + os.Getenv("USER") + "/bin",
		"/run/current-system/sw/bin",
		"/nix/var/nix/profiles/default/bin",
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, "bin"),
	}
	parts := filepath.SplitList(os.Getenv("PATH"))
	have := make(map[string]bool, len(parts))
	for _, p := range parts {
		have[p] = true
	}
	for _, p := range extra {
		if !have[p] {
			parts = append(parts, p)
		}
	}
	os.Setenv("PATH", strings.Join(parts, string(os.PathListSeparator)))
}

// Open opens a URL or file with the desktop's default handler.
func Open(target string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, target)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s %s: %w", name, target, err)
	}
	go cmd.Wait()
	return nil
}

// OpenText opens a file in a text editor (macOS would otherwise pick an
// arbitrary app for .yaml).
func OpenText(path string) error {
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("open", "-t", path)
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		return nil
	}
	return Open(path)
}

const maxLogSize = 1 << 20

// OpenLog opens path for appending, rotating it to path+".1" when it exceeds
// 1 MiB. The caller owns the returned file.
func OpenLog(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxLogSize {
		_ = os.Rename(path, path+".1")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

var ErrAlreadyRunning = errors.New("another instance is already running")

// Lock takes an exclusive, non-blocking lock so only one instance runs. The
// returned file must be kept open for the lifetime of the process.
func Lock(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("%w (lock %s)", ErrAlreadyRunning, path)
	}
	return f, nil
}
