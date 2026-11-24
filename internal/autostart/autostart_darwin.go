package autostart

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const label = "com.opsidao.review_requested_reminder"

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), nil
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func Plist(exe, path, logFile string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key><array><string>%s</string><string>run</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
  <key>ProcessType</key><string>Interactive</string>
  <key>EnvironmentVariables</key><dict><key>PATH</key><string>%s</string></dict>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, label, xmlEscape(exe), xmlEscape(path), xmlEscape(logFile), xmlEscape(logFile))
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

func install(exe string) (string, error) {
	path, err := plistPath()
	if err != nil {
		return "", err
	}
	home, _ := os.UserHomeDir()
	logFile := filepath.Join(home, "Library", "Logs", "review_requested_reminder.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	// Re-installing: unload any previous definition first so changes apply.
	_ = exec.Command("launchctl", "bootout", domain()+"/"+label).Run()
	if err := os.WriteFile(path, []byte(Plist(exe, os.Getenv("PATH"), logFile)), 0o644); err != nil {
		return "", err
	}
	if out, err := exec.Command("launchctl", "bootstrap", domain(), path).CombinedOutput(); err != nil {
		return "", fmt.Errorf("launchctl bootstrap: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return fmt.Sprintf("Installed LaunchAgent %s (started now; logs in %s)", path, logFile), nil
}

func uninstall() (string, error) {
	path, err := plistPath()
	if err != nil {
		return "", err
	}
	_ = exec.Command("launchctl", "bootout", domain()+"/"+label).Run()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return fmt.Sprintf("Removed LaunchAgent %s", path), nil
}
