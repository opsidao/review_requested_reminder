package notify

import (
	"log"
	"os/exec"
)

// darwinNotifier uses terminal-notifier when installed (clickable, opens the
// URL) and falls back to osascript (not clickable).
type darwinNotifier struct {
	appName string
}

func newPlatform(appName string) Notifier {
	if _, err := exec.LookPath("terminal-notifier"); err != nil {
		log.Printf("terminal-notifier not found; notifications won't be clickable (brew install terminal-notifier)")
	}
	return &darwinNotifier{appName: appName}
}

func (d *darwinNotifier) Notify(n Notification) error {
	if path, err := exec.LookPath("terminal-notifier"); err == nil {
		args := []string{"-title", d.appName, "-subtitle", n.Title, "-message", n.Body}
		if n.URL != "" {
			// -group replaces an older notification for the same PR instead of stacking.
			args = append(args, "-open", n.URL, "-group", n.URL)
		}
		return exec.Command(path, args...).Run()
	}
	// Pass text via argv to avoid AppleScript string escaping issues.
	return exec.Command("osascript",
		"-e", "on run argv",
		"-e", "display notification (item 3 of argv) with title (item 1 of argv) subtitle (item 2 of argv)",
		"-e", "end run",
		d.appName, n.Title, n.Body,
	).Run()
}

func (d *darwinNotifier) Close() {}
