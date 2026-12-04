**DISCLAIMER**: This is 100% vibecoded, if you're not ok with that this is not for you

# review_requested_reminder

A small menu bar / system tray app for macOS and Linux that periodically asks
GitHub (via the [`gh`](https://cli.github.com/) CLI) for open pull requests
where **you** were requested as a reviewer, and reminds you with desktop
notifications.

- Skips Dependabot (configurable list of authors), draft PRs and archived repos.
- Notifies once when a PR shows up, then re-reminds every *remind interval*
  while it's still pending. A PR that leaves your queue and comes back (e.g.
  re-requested) notifies immediately.
- More than 5 due PRs at once → 5 notifications plus one "…and N more" summary.
- Tray menu: pending PRs (click to open), *Check now*, *Pause*, *Check every*,
  *Remind again after*, *Open config*, *Open log*, *Quit*. The pending count is shown next
  to the icon on macOS and in the tooltip on Linux.
- Failures (gh missing / logged out / offline) turn the icon into a warning,
  show the error in the menu and send a single notification until recovery.

## Requirements

- `gh`, authenticated (`gh auth login`).
- **macOS:** optionally `brew install terminal-notifier` to make notifications
  clickable (otherwise they're plain `osascript` notifications; use the tray
  menu to open PRs).
- **Linux:** a StatusNotifierItem tray. KDE Plasma supports it natively;
  GNOME needs the [AppIndicator and KStatusNotifierItem Support](https://extensions.gnome.org/extension/615/appindicator-support/)
  extension (preinstalled on Ubuntu). Notifications use the freedesktop D-Bus
  service and open the PR when clicked.

## Install

```sh
make install          # builds, copies to ~/.local/bin and registers login start
```

`install` writes a LaunchAgent (`~/Library/LaunchAgents/com.opsidao.review_requested_reminder.plist`,
started immediately, logs in `~/Library/Logs/review_requested_reminder.log`) on
macOS, or an XDG autostart entry (`~/.config/autostart/review_requested_reminder.desktop`)
on Linux. `make uninstall` reverts it.

### macOS app (Spotlight)

```sh
make install-app      # builds "Review Requested Reminder.app" into /Applications
```

Launch it from Spotlight or Finder. It lives only in the menu bar (no Dock
icon), and launching it again while running does nothing. To also start it at
login, run `"/Applications/Review Requested Reminder.app/Contents/MacOS/review_requested_reminder" install`.
`make app` builds the bundle into `bin/app.noindex/` (kept out of Spotlight),
`APPS_DIR=~/Applications make install-app` installs it per-user, and
`make uninstall-app` removes it. The bundle is ad-hoc signed, which is enough
for locally built apps.

### Nix

```sh
nix run github:opsidao/review_requested_reminder            # try it
nix profile install github:opsidao/review_requested_reminder
review_requested_reminder install                           # optional: start at login
```

The flake provides `packages.default`, `apps.default`, `overlays.default`
(adds `pkgs.review_requested_reminder`) and a `devShells.default` with Go,
gopls, goreleaser and gh. The package bundles `gh` (plus `xdg-utils` on Linux
and `terminal-notifier` on macOS) as fallbacks on `PATH`. `install` registers
the stable profile path (e.g. `~/.nix-profile/bin`), never a `/nix/store` path.

Prebuilt binaries are published on tagged releases (`v*`) by goreleaser.

## Usage

```
review_requested_reminder [run|check|install|uninstall|version]
```

`check` prints what the app would consider pending, which is handy to tune filters.

## Configuration

`$XDG_CONFIG_HOME/review_requested_reminder/config.yaml` (default
`~/.config/review_requested_reminder/config.yaml`, on macOS too). It's created
with defaults on first run, re-read on every check, and rewritten when you
change settings from the tray.

```yaml
check_interval: 15m          # min 1m; tray presets: 1m 5m 15m 30m 1h 2h
remind_interval: 1h          e or "never"; tray presets: 30m 1h 2h 4h never
include_team_requests: false # true = also PRs requested from your teams
skip_drafts: true
exclude_authors:
  - dependabot[bot]
orgs: []                     # e.g. [primait] to restrict to some owners
```

Notification history lives next to it in `state.json`. *Pause* is not
persisted: restarting the app resumes checks.

## Development

```sh
make test vet build
make linux            # cross-compile Linux binaries (pure Go)
make darwin           # macOS binaries (cgo; must run on a Mac)
nix develop           # dev shell with the toolchain
```

When Go dependencies change, update `vendorHash` in `nix/package.nix`: set it
to `lib.fakeHash`, run `nix build` and copy the `got:` hash.
