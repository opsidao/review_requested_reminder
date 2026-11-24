package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func desktopPath() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "autostart", "review_requested_reminder.desktop"), nil
}

// quoteExec quotes an argument per the Desktop Entry spec's Exec rules.
func quoteExec(s string) string {
	r := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`)
	return `"` + r.Replace(s) + `"`
}

func DesktopEntry(exe string) string {
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Review Requested Reminder
Comment=Reminds you about GitHub PRs awaiting your review
Exec=%s run
Icon=mail-unread
Terminal=false
X-GNOME-Autostart-enabled=true
X-KDE-autostart-after=panel
`, quoteExec(exe))
}

func install(exe string) (string, error) {
	path, err := desktopPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(DesktopEntry(exe)), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("Installed autostart entry %s (starts at next login; run `%s run &` to start now)", path, exe), nil
}

func uninstall() (string, error) {
	path, err := desktopPath()
	if err != nil {
		return "", err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return fmt.Sprintf("Removed autostart entry %s", path), nil
}
