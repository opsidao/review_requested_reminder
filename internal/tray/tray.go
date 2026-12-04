// Package tray wires the scheduler, GitHub fetching, notifications and the
// system tray menu together.
package tray

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"sync"
	"time"

	"fyne.io/systray"

	"github.com/opsidao/review_requested_reminder/internal/config"
	"github.com/opsidao/review_requested_reminder/internal/ghprs"
	"github.com/opsidao/review_requested_reminder/internal/icon"
	"github.com/opsidao/review_requested_reminder/internal/notify"
	"github.com/opsidao/review_requested_reminder/internal/platform"
	"github.com/opsidao/review_requested_reminder/internal/reminder"
)

var (
	CheckPresets  = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour}
	RemindPresets = []time.Duration{30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 0}
)

const (
	// Pending PRs listed in the menu; systray can't cheaply rebuild menus, so
	// a fixed pool of items is shown/hidden.
	menuSlots    = 25
	fetchTimeout = 90 * time.Second
	notifTitle   = "Review requested"
)

type App struct {
	cfgPath   string
	logPath   string
	statePath string
	notifier  notify.Notifier
	run       ghprs.Runner

	mu  sync.Mutex
	cfg config.Config
	st  *reminder.State
	// Menu-slot URLs, guarded by mu.
	slotURLs     [menuSlots]string
	paused       bool
	lastErr      error
	errNotified  bool
	pendingCount int
	lastChecked  time.Time

	checkNow   chan struct{}
	reschedule chan struct{}

	mStatus, mPending, mAll, mMore, mPause  *systray.MenuItem
	mSlots                                  [menuSlots]*systray.MenuItem
	mCheck, mRemind                         []*systray.MenuItem
	mCheckNow, mOpenConfig, mOpenLog, mQuit *systray.MenuItem
}

func New(cfgDir string, cfg config.Config, st *reminder.State, notifier notify.Notifier) *App {
	return &App{
		cfgPath:    config.Path(cfgDir),
		logPath:    config.LogPath(cfgDir),
		statePath:  reminder.StatePath(cfgDir),
		notifier:   notifier,
		run:        ghprs.ExecGH,
		cfg:        cfg,
		st:         st,
		checkNow:   make(chan struct{}, 1),
		reschedule: make(chan struct{}, 1),
	}
}

// Run blocks until the user quits.
func (a *App) Run() { systray.Run(a.onReady, func() { a.notifier.Close() }) }

func (a *App) onReady() {
	a.setIcon(icon.Idle)
	systray.SetTooltip("Review Requested Reminder")

	a.mStatus = systray.AddMenuItem("Starting…", "")
	a.mStatus.Disable()
	a.mPending = systray.AddMenuItem("Pending reviews", "PRs awaiting your review")
	for i := range a.mSlots {
		a.mSlots[i] = a.mPending.AddSubMenuItem("", "")
		a.mSlots[i].Hide()
		go a.openOnClick(a.mSlots[i], i)
	}
	a.mMore = a.mPending.AddSubMenuItem("", "")
	a.mMore.Disable()
	a.mMore.Hide()
	a.mPending.AddSeparator()
	a.mAll = a.mPending.AddSubMenuItem("Open all on GitHub", "Pending reviews on github.com, using your filters")
	systray.AddSeparator()

	a.mCheckNow = systray.AddMenuItem("Check now", "")
	a.mPause = systray.AddMenuItemCheckbox("Pause", "Stop periodic checks until resumed or restarted", false)

	freq := systray.AddMenuItem("Check every", "How often to query GitHub")
	for _, d := range CheckPresets {
		item := freq.AddSubMenuItemCheckbox(config.Duration(d).String(), "", false)
		a.mCheck = append(a.mCheck, item)
		go a.onPreset(item, d, a.setCheckInterval)
	}
	remind := systray.AddMenuItem("Remind again after", "Re-notify about PRs still pending")
	for _, d := range RemindPresets {
		item := remind.AddSubMenuItemCheckbox(config.Duration(d).String(), "", false)
		a.mRemind = append(a.mRemind, item)
		go a.onPreset(item, d, a.setRemindInterval)
	}
	a.mOpenConfig = systray.AddMenuItem("Open config", a.cfgPath)
	a.mOpenLog = systray.AddMenuItem("Open log", a.logPath)
	systray.AddSeparator()
	a.mQuit = systray.AddMenuItem("Quit", "")

	a.refreshPresetChecks()
	go a.handleMenu()
	go a.loop()
}

func (a *App) setIcon(v icon.Variant) {
	if runtime.GOOS == "darwin" {
		systray.SetTemplateIcon(icon.Template(v), icon.Template(v))
		return
	}
	systray.SetIcon(icon.Colored(v))
}

func (a *App) handleMenu() {
	for {
		select {
		case <-a.mCheckNow.ClickedCh:
			a.triggerCheck()
		case <-a.mPause.ClickedCh:
			a.mu.Lock()
			a.paused = !a.paused
			paused := a.paused
			a.mu.Unlock()
			log.Printf("paused=%t", paused)
			if paused {
				a.mPause.Check()
			} else {
				a.mPause.Uncheck()
				a.triggerCheck()
			}
			a.render()
		case <-a.mAll.ClickedCh:
			a.mu.Lock()
			cfg := a.cfg
			a.mu.Unlock()
			a.open(cfg.SearchURL())
		case <-a.mOpenConfig.ClickedCh:
			if err := platform.OpenText(a.cfgPath); err != nil {
				log.Printf("open config: %v", err)
			}
		case <-a.mOpenLog.ClickedCh:
			if err := platform.OpenText(a.logPath); err != nil {
				log.Printf("open log: %v", err)
			}
		case <-a.mQuit.ClickedCh:
			log.Print("quit requested")
			systray.Quit()
			return
		}
	}
}

func (a *App) openOnClick(item *systray.MenuItem, slot int) {
	for range item.ClickedCh {
		a.mu.Lock()
		url := a.slotURLs[slot]
		a.mu.Unlock()
		if url != "" {
			a.open(url)
		}
	}
}

func (a *App) open(url string) {
	if err := platform.Open(url); err != nil {
		log.Printf("%v", err)
	}
}

func (a *App) onPreset(item *systray.MenuItem, d time.Duration, apply func(config.Duration)) {
	for range item.ClickedCh {
		apply(config.Duration(d))
	}
}

func (a *App) setCheckInterval(d config.Duration) {
	a.updateConfig(func(c *config.Config) { c.CheckInterval = d })
	select {
	case a.reschedule <- struct{}{}:
	default:
	}
}

func (a *App) setRemindInterval(d config.Duration) {
	a.updateConfig(func(c *config.Config) { c.RemindInterval = d })
}

func (a *App) updateConfig(mutate func(*config.Config)) {
	a.mu.Lock()
	mutate(&a.cfg)
	cfg := a.cfg
	a.mu.Unlock()
	log.Printf("config updated: check every %s, remind after %s", cfg.CheckInterval, cfg.RemindInterval)
	if err := config.Save(a.cfgPath, cfg); err != nil {
		log.Printf("saving config: %v", err)
	}
	a.refreshPresetChecks()
}

func (a *App) refreshPresetChecks() {
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	setChecks(a.mCheck, CheckPresets, time.Duration(cfg.CheckInterval))
	setChecks(a.mRemind, RemindPresets, time.Duration(cfg.RemindInterval))
}

func setChecks(items []*systray.MenuItem, presets []time.Duration, current time.Duration) {
	for i, item := range items {
		if presets[i] == current {
			item.Check()
		} else {
			item.Uncheck()
		}
	}
}

func (a *App) triggerCheck() {
	select {
	case a.checkNow <- struct{}{}:
	default:
	}
}

// loop runs checks serially: on start, every check interval (unless paused)
// and on demand.
func (a *App) loop() {
	a.check()
	timer := time.NewTimer(a.interval())
	for {
		select {
		case <-timer.C:
			a.mu.Lock()
			paused := a.paused
			a.mu.Unlock()
			if !paused {
				a.check()
			}
		case <-a.checkNow:
			a.check()
		case <-a.reschedule:
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(a.interval())
	}
}

func (a *App) interval() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Duration(a.cfg.CheckInterval)
}

// reloadConfig picks up manual edits to the config file.
func (a *App) reloadConfig() error {
	cfg, err := config.Load(a.cfgPath)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg = cfg
	a.mu.Unlock()
	a.refreshPresetChecks()
	return nil
}

func (a *App) check() {
	if err := a.reloadConfig(); err != nil {
		a.fail(fmt.Errorf("config: %w", err))
		return
	}
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()
	prs, err := ghprs.Fetch(ctx, a.run, cfg.Query())
	if err != nil {
		a.fail(err)
		return
	}
	pending := ghprs.Filter(prs, cfg.ExcludeAuthors, cfg.SkipDrafts)
	log.Printf("check ok: %d fetched, %d pending", len(prs), len(pending))

	a.mu.Lock()
	plan := a.st.Update(pending, time.Now(), time.Duration(cfg.RemindInterval))
	a.lastErr = nil
	a.errNotified = false
	a.pendingCount = len(pending)
	a.lastChecked = time.Now()
	a.mu.Unlock()
	if err := a.st.Save(a.statePath); err != nil {
		log.Printf("saving state: %v", err)
	}

	a.deliver(plan, cfg.SearchURL())
	a.renderPending(pending)
	a.render()
}

func (a *App) deliver(plan reminder.Plan, allURL string) {
	for _, pr := range plan.Individual {
		a.send(notify.Notification{
			Title: fmt.Sprintf("%s #%d", pr.Repo, pr.Number),
			Body:  fmt.Sprintf("%s\nby %s", pr.Title, pr.Author),
			URL:   pr.URL,
		})
	}
	if plan.Summarized > 0 {
		a.send(notify.Notification{
			Title: notifTitle,
			Body:  fmt.Sprintf("…and %d more PRs awaiting your review — see the tray menu", plan.Summarized),
			URL:   allURL,
		})
	}
}

func (a *App) send(n notify.Notification) {
	log.Printf("notify: %q — %s", n.Title, n.Body)
	if err := a.notifier.Notify(n); err != nil {
		log.Printf("notify: %v", err)
	}
}

func (a *App) fail(err error) {
	log.Printf("check failed: %v", err)
	a.mu.Lock()
	a.lastErr = err
	first := !a.errNotified
	a.errNotified = true
	a.mu.Unlock()
	if first {
		a.send(notify.Notification{Title: "Review reminder: check failed", Body: err.Error()})
	}
	a.render()
}

func (a *App) renderPending(pending []ghprs.PR) {
	a.mu.Lock()
	for i := range a.slotURLs {
		a.slotURLs[i] = ""
	}
	for i := 0; i < len(pending) && i < menuSlots; i++ {
		a.slotURLs[i] = pending[i].URL
	}
	a.mu.Unlock()

	for i, item := range a.mSlots {
		if i < len(pending) {
			pr := pending[i]
			item.SetTitle(truncate(fmt.Sprintf("%s #%d: %s", pr.Repo, pr.Number, pr.Title), 90))
			item.SetTooltip(pr.URL)
			item.Show()
		} else {
			item.Hide()
		}
	}
	if extra := len(pending) - menuSlots; extra > 0 {
		a.mMore.SetTitle(fmt.Sprintf("…and %d more", extra))
		a.mMore.Show()
	} else {
		a.mMore.Hide()
	}
	a.mPending.SetTitle(fmt.Sprintf("Pending reviews (%d)", len(pending)))
}

// render updates the icon, title, tooltip and status line from current state.
func (a *App) render() {
	a.mu.Lock()
	lastErr, paused, count, lastChecked := a.lastErr, a.paused, a.pendingCount, a.lastChecked
	a.mu.Unlock()

	status := "Not checked yet"
	if !lastChecked.IsZero() {
		status = fmt.Sprintf("Last checked %s", lastChecked.Format("15:04"))
	}
	switch {
	case lastErr != nil:
		a.setIcon(icon.Warning)
		status = "⚠ " + truncate(lastErr.Error(), 80)
	case count > 0:
		a.setIcon(icon.Pending)
	default:
		a.setIcon(icon.Idle)
	}
	if paused {
		status += " (paused)"
	}
	a.mStatus.SetTitle(status)

	if count > 0 {
		systray.SetTitle(fmt.Sprint(count))
		systray.SetTooltip(fmt.Sprintf("%d PR(s) awaiting your review", count))
	} else {
		systray.SetTitle("")
		systray.SetTooltip("No PRs awaiting your review")
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
