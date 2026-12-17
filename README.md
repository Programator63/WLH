# WLH — web local host

English · [Русский](README.ru.md)

A macOS app that runs local sites, bots and databases. Like Laravel Herd, but with no subscriptions, accounts or telemetry.

- **Sites** on PHP and Node.js, and any process of your own (bots, workers): a site is a folder and a start command.
- **Own domain and HTTPS:** every site gets a domain and a local certificate, no port in the address.
- **Databases:** PostgreSQL, MySQL and Redis are created and started from the app, with a password and ready-made connection examples.
- **Versions** of PHP, Node.js and database engines are installed from the app through Homebrew and chosen per site.
- **Projects** group sites and databases; on the home screen they are modules of one circuit board.
- **.env** of a site is edited in the app and can be created from `.env.example`.
- **Languages:** English and Russian, switched in Settings.

## Install

1. Download [WLH.dmg](https://github.com/Programator63/WLH/releases/latest/download/WLH.dmg) and open it.
2. Drag WLH to Applications.
3. First launch. The app is not signed with an Apple certificate, so macOS says it cannot verify it. Click Done, open System Settings → Privacy & Security and click Open Anyway at the bottom. On macOS 14 and older, right-click the app → Open is enough. The same in one command:

```bash
xattr -dr com.apple.quarantine /Applications/WLH.app
```

Installing PHP, Node.js and database versions needs [Homebrew](https://brew.sh).

## First steps

1. **Certificate.** Click “Trust the certificate” — macOS asks for your password. After that browsers open local sites without warnings.
2. **Site.** Sites → Add site: folder, type, domain and a port from 1024 up. `*.localhost` domains work right away; for others WLH offers to add a line to `/etc/hosts`.
3. **Database.** Databases → Add database. The address, a terminal command and `.env` lines are on the database page, Connection tab.

Closing the window does not stop your sites: WLH stays as an icon in the menu bar. From the icon you can open the window and start or stop any site or database; “Quit WLH” stops everything and exits. On the next launch whatever was running starts again.

## Updates

Every 6 hours WLH asks GitHub for the latest release number and shows an Update button if it is newer. This is the only network request the app makes, and it carries no data about you or your sites. The update is downloaded only when you click the button.

## Where the data lives

Everything is stored on your computer in `~/.lokal`: the site list, project colors, certificate keys and database data. Database passwords are stored there in plain text — these are development databases, do not keep production data in them.

## Build from source

You need Go 1.26+ and the Xcode command line tools.

```bash
./build.sh 0.1.0
```

This produces `dist/WLH.app`, `dist/WLH.dmg` and `dist/WLH-macos.zip`. To run without packaging use `go run .`; such a build does not look for updates.

To work on the interface in a browser:

```bash
LOKAL_HEADLESS=1 LOKAL_UI_PORT=7788 LOKAL_HTTP_PORT=8080 LOKAL_HTTPS_PORT=8443 LOKAL_DATA=/tmp/wlh-dev go run .
```

## Code layout

One Go package and an interface with no build step: files from `ui/` are embedded in the binary and served as they are. Comments in the code are in Russian.

| Where | What |
|---|---|
| `main.go` | startup, shared state, the window |
| `site.go`, `process.go` | sites and their processes |
| `database.go`, `env.go`, `runtimes.go` | databases, the `.env` file, Homebrew versions |
| `cert.go`, `proxy.go` | certificates and the HTTPS proxy |
| `api*.go` | the panel's HTTP API: shared, sites, projects, the app itself |
| `i18n.go`, `ui/lang/` | languages |
| `update.go` | updates from GitHub releases |
| `tray_darwin.*` | the window, menus and the macOS menu bar icon |
| `ui/js/app.js`, `ui/js/pages/` | interface state and one file per page |
| `ui/js/scene.js` | the board on the home screen |

A new page is a file in `ui/js/pages/` with a render function, a line in `index.html` and a call in `render()` in `app.js`. A new API area is a `…Routes(mux)` function in its own file and a call in `routes()`.

## Adding a language

The source language is Russian: the string in the code is the translation key.

1. Copy `ui/lang/en.json` to `ui/lang/<code>.json`, for example `de.json`.
2. Put the language name in `_name` and translate the values; keep the `%s`, `%d` and `{0}` placeholders as they are.
3. Run `go test ./...` — the test lists missing and extra strings.

The language then appears in Settings by itself. Wrap new strings in `tr("…")` in Go, `tr('…')` in JS and `T(@"…")` in the menus; text in `index.html` is translated when it matches a dictionary key.

## Releasing a version

GitHub Actions builds a release from a tag:

```bash
git tag v0.1.0 && git push origin v0.1.0
```

A few minutes later `WLH.dmg` and `WLH-macos.zip` for Apple Silicon and Intel appear in the releases, and installed copies offer to update.

## Limits

- macOS 11 or newer only.
- PHP runs on the built-in `php -S` server — for development, not for load.
- WLH starts MongoDB if it is already installed, but does not install it or set its password.
- The `/etc/hosts` line is not removed when a site is deleted.
