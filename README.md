<div align="center">

<img src="icon.svg" width="112" alt="WLH">

# WLH — web local host

Local sites, bots and databases on your Mac.<br>Your own domain, HTTPS and the PHP version you need — no subscriptions, accounts or telemetry.

[![release](https://img.shields.io/github/v/release/Programator63/WLH?label=release&color=d63a34)](https://github.com/Programator63/WLH/releases/latest)
![macOS](https://img.shields.io/badge/macOS-11%2B-111111?logo=apple&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.26-111111?logo=go&logoColor=white)
![telemetry](https://img.shields.io/badge/telemetry-none-111111)

**[⬇ Download for macOS](https://github.com/Programator63/WLH/releases/latest/download/WLH.dmg)** · [Website](https://programator63.github.io/WLH/)

**English** · [Русский](README.ru.md)

[Features](#features) · [Install](#install) · [First five minutes](#first-five-minutes) · [FAQ](#faq)

<br>

<img src="docs/screenshots/en/board.jpg" width="900" alt="Home screen: a motherboard where projects are modules and sites and databases are parts">

</div>

You are building a Laravel site, a Node.js bot runs next to it, and both need a database. Usually that means three terminals, `php artisan serve`, `brew services` and an address like `localhost:8000`.

WLH turns that into one window. Add a folder and you get `https://shop.localhost` with a real padlock in the browser. Close the window and everything keeps running while the app sits in the menu bar.

It is built in the spirit of Laravel Herd, except all of it is free: nothing is behind a subscription and there is nothing to sign in to.

## Features

### Projects

Everything lives in projects: the sites, bots and databases of one project sit on its page and start with one button. Each project has its own color and a logo — made from its name or uploaded. The Environment tab holds shared variables and PHP settings: every site and every command in the project gets them, and a value set on the site itself wins.

<p align="center"><img src="docs/screenshots/en/projects.jpg" width="820" alt="Project cards"></p>

### Sites and bots

A site is a folder and a start command. You add one in three steps: the base (PHP, Node.js or your own command), the version, then the name and folder. For PHP and Node.js the command is filled in; for anything else (a bot, a worker, whatever) you write your own. Each site has its own domain, port and PHP or Node.js version. Settings, environment variables and the `.env` file live on the site page; `.env` can be created from `.env.example` in one click. If dependencies are not installed, WLH says so and installs them with a button: `composer install` or `npm install`. If a site crashes, it tells you why in a few words and shows the full error on click.

<p align="center"><img src="docs/screenshots/en/sites.jpg" width="820" alt="Project page: sites, bots and databases"></p>

### A console instead of a terminal

The Logs tab is the site's console: coloured process output and a command line. `php artisan migrate`, `composer require`, `npm run build` run in the site folder with its PHP or Node.js version and its variables. WLH brings its own Composer, so there is nothing to install separately.

<p align="center"><img src="docs/screenshots/en/console.jpg" width="820" alt="Site console with command output and an input line"></p>

### Databases

PostgreSQL, MySQL and Redis are created and started from the app. The database page gives you a ready address, a terminal command and the lines for `.env` — just copy them. The main user password is changed there too.

<p align="center"><img src="docs/screenshots/en/database.jpg" width="820" alt="Database page with connection examples"></p>

### Mail for development

WLH catches the mail your site sends: point the site's SMTP settings at `127.0.0.1:1025` and the message shows up in the Mail tab instead of a real inbox. It reads like regular mail: HTML, text, attachments, source. A new message raises a notification. Nothing leaves your computer.

<p align="center"><img src="docs/screenshots/en/mail.jpg" width="820" alt="Mail: message list and an open message"></p>

### Versions without the hassle

PHP, Node.js, PostgreSQL and Composer install with a button: WLH downloads them into its own folder and does not depend on what is installed on your Mac. PHP sites are served by WLH itself through PHP-FPM — no commands, no ports. One site can run PHP 8.2 and its neighbour 8.5 without getting in each other’s way. PHP settings apply to all sites or to one, and PECL extensions are installed from the version page.

<p align="center"><img src="docs/screenshots/en/runtimes.jpg" width="820" alt="Runtimes: PHP, Composer, Node.js, PostgreSQL, MySQL and Redis with installed versions"></p>

### Also

- **The motherboard.** A project is a module, sites are chips, databases are capacitors. Running parts glow, crashed ones turn red. The processor, memory and drive show the real load of your computer. You can rotate and zoom the board.
- **Notifications.** A site crashed, a message arrived, an install finished, a new version is out — the message shows in the window, or in the macOS Notification Center when the window is closed.
- **Menu bar icon.** Start or stop any site without opening the window.
- **Updates.** The app notices a new version and installs it when you click.
- **Two languages.** English and Russian, switched in settings.

## Install

1. Download [WLH.dmg](https://github.com/Programator63/WLH/releases/latest/download/WLH.dmg) and open it.
2. Drag WLH to Applications.
3. Launch it. The first time, macOS says it cannot verify the app — that happens with every app that has no paid Apple signature. Click Done, open System Settings → Privacy & Security and click Open Anyway at the bottom. You only do this once.

If you would rather skip Settings, one terminal command does the same:

```bash
xattr -dr com.apple.quarantine /Applications/WLH.app
```

Nobody ships ready-made MySQL and Redis for macOS — those install through [Homebrew](https://brew.sh), if you have it. Runs on macOS 11 and later, Apple Silicon and Intel.

## First five minutes

1. **Trust the certificate.** The Trust certificate button is at the top of the window — macOS asks for your password. After that the browser stops warning about local sites.
2. **Create a project and add a site.** Projects → Create project, then Add site on its page: base, version, folder and domain. `.localhost` domains work right away. For others (say, `shop.test`) WLH offers to add a line to `/etc/hosts` — and can remember the choice.
3. **Start a database.** Add database on the same page, then the Connection tab — copy the lines into the site’s `.env`.

You can close the window: sites keep running and WLH stays in the menu bar. Quit WLH in the icon’s menu stops everything. On the next launch, whatever was running starts again.

## FAQ

**Does the app send anything to the internet?**<br>
One thing only: every 6 hours it asks GitHub for the latest version number. Nothing about you or your sites is in that request. An update is downloaded only when you click the button.

**Where is my data?**<br>
In `~/.lokal` on your computer: the list of sites, certificate keys, database files and caught mail. Database passwords are stored there in plain text — these are development databases, do not keep production data in them.

**Which port should a site use?**<br>
Any port from 1024 up. Ports 80 and 443 belong to WLH itself: it takes the request by domain and passes it to the site. You never type the port in the address.

**My Vite site does not open by domain.**<br>
Add the domain to `server.allowedHosts` in `vite.config.js` — by default Vite only answers to `localhost`.

**What is missing?**<br>
Windows and Linux versions. The PHP builds WLH downloads lack `pdo_pgsql` and `pdo_sqlite`, and extensions cannot be added to them — use PHP from Homebrew for that. Commands that ask questions (`php artisan tinker`) do not work in the console. MongoDB runs if it is already installed, but WLH does not install it. The line in `/etc/hosts` stays after a site is removed.

## For developers

<details>
<summary>Building, code layout, adding a language, releasing</summary>

### Build from source

You need Go 1.26+ and the Xcode command line tools.

```bash
./build.sh 0.5.0
```

This produces `dist/WLH.app`, `dist/WLH.dmg` and `dist/WLH-macos.zip`. To run without packaging use `go run .`; such a build does not look for updates.

To work on the interface in a browser:

```bash
LOKAL_HEADLESS=1 LOKAL_UI_PORT=7788 LOKAL_HTTP_PORT=8080 LOKAL_HTTPS_PORT=8443 LOKAL_DATA=/tmp/wlh-dev go run .
```

### Code layout

One Go package and an interface with no build step: files from `ui/` are embedded in the binary and served as they are. Comments in the code are in Russian.

| Where | What |
|---|---|
| `main.go` | startup, shared state, the window |
| `site.go`, `process.go` | sites and their processes |
| `database.go`, `env.go`, `runtimes.go` | databases, the `.env` file, runtime downloads |
| `console.go`, `deps.go` | commands in the site folder, dependency installs |
| `mail.go` | local mail: receiving messages over SMTP and reading them |
| `notices.go`, `sysload_darwin.go` | notifications, computer load for the board |
| `server.go` | built-in server for PHP: files and FastCGI |
| `cert.go`, `proxy.go` | certificates and the HTTPS proxy |
| `api*.go` | the panel's HTTP API: shared, sites, projects, the app itself |
| `i18n.go`, `ui/lang/` | languages |
| `update.go` | updates from GitHub releases |
| `tray_darwin.*` | the window, menus and the macOS menu bar icon |
| `ui/js/app.js`, `ui/js/pages/` | interface state and one file per page |
| `ui/js/scene.js` | the board on the home screen |
| `docs/` | the project website (GitHub Pages), the brand book and screenshots |

A new page is a file in `ui/js/pages/` with a render function, a line in `index.html` and a call in `render()` in `app.js`. A new API area is a `…Routes(mux)` function in its own file and a call in `routes()`.

### Adding a language

The source language is Russian: the string in the code is the translation key.

1. Copy `ui/lang/en.json` to `ui/lang/<code>.json`, for example `de.json`.
2. Put the language name in `_name` and translate the values; keep the `%s`, `%d` and `{0}` placeholders as they are.
3. Run `go test ./...` — the test lists missing and extra strings.

The language then appears in Settings by itself. Wrap new strings in `tr("…")` in Go, `tr('…')` in JS and `T(@"…")` in the menus; text in `index.html` is translated when it matches a dictionary key.

### Releasing a version

GitHub Actions builds a release from a tag:

```bash
git tag v0.5.0 && git push origin v0.5.0
```

A few minutes later `WLH.dmg` and `WLH-macos.zip` for Apple Silicon and Intel appear in the releases, and installed copies offer to update.

</details>

Notes for AI agents working on this code live in [`agents/`](agents/README.md).

---

<div align="center"><sub>Made so local development does not need a subscription.</sub></div>
