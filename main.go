// Command review_requested_reminder sits in the menu bar / system tray and
// periodically reminds you about GitHub PRs awaiting your review.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/opsidao/review_requested_reminder/internal/autostart"
	"github.com/opsidao/review_requested_reminder/internal/config"
	"github.com/opsidao/review_requested_reminder/internal/ghprs"
	"github.com/opsidao/review_requested_reminder/internal/notify"
	"github.com/opsidao/review_requested_reminder/internal/platform"
	"github.com/opsidao/review_requested_reminder/internal/reminder"
	"github.com/opsidao/review_requested_reminder/internal/tray"
)

var version = "dev"

const usage = `Usage: review_requested_reminder [command]

Commands:
  run         Start the tray app (default)
  check       Print the PRs currently awaiting your review and exit
  install     Start automatically at login (LaunchAgent / XDG autostart)
  uninstall   Remove the login item
  version     Print the version
`

func main() {
	log.SetFlags(log.LstdFlags)
	platform.AugmentPath()

	cmd := "run"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "run":
		err = run()
	case "check":
		err = check()
	case "install":
		err = printResult(autostart.Install())
	case "uninstall":
		err = printResult(autostart.Uninstall())
	case "version", "--version", "-v":
		fmt.Println(version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func printResult(msg string, err error) error {
	if err == nil {
		fmt.Println(msg)
	}
	return err
}

func run() error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	lock, err := platform.Lock(filepath.Join(dir, ".lock"))
	if err != nil {
		if errors.Is(err, platform.ErrAlreadyRunning) {
			// Exit cleanly so launchd's KeepAlive doesn't respawn us in a loop.
			log.Print(err)
			return nil
		}
		return err
	}
	defer lock.Close()

	if f, err := platform.OpenLog(config.LogPath(dir)); err != nil {
		log.Printf("log file: %v", err)
	} else {
		defer f.Close()
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	}
	log.Printf("starting %s", version)
	defer log.Print("exiting")

	cfg, err := config.Load(config.Path(dir))
	if err != nil {
		// Start with defaults; the tray shows the error on the first check.
		log.Printf("config: %v", err)
	}
	st, err := reminder.LoadState(reminder.StatePath(dir))
	if err != nil {
		log.Printf("state: %v (starting fresh)", err)
	}
	tray.New(dir, cfg, st, notify.New("Review Requested Reminder")).Run()
	return nil
}

func check() error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	cfg, err := config.Load(config.Path(dir))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	prs, err := ghprs.Fetch(ctx, ghprs.ExecGH, cfg.Query())
	if err != nil {
		return err
	}
	pending := ghprs.Filter(prs, cfg.ExcludeAuthors, cfg.SkipDrafts)
	fmt.Printf("%d PR(s) awaiting your review (%d filtered out)\n", len(pending), len(prs)-len(pending))
	for _, pr := range pending {
		fmt.Printf("  %s #%d %s (by %s)\n    %s\n", pr.Repo, pr.Number, pr.Title, pr.Author, pr.URL)
	}
	return nil
}
