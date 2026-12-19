# Gotchas

Each entry: what happened, why, what to do. Add new ones at the bottom.

## A hidden `<dialog>` swallows the dialogs nested in it

A duplicated opening `<dialog id="editDialog">` tag made every later dialog a child of a closed one. `showModal()` then opened them with zero size: the page was blocked and looked frozen, and the confirm before an update could not be seen or clicked. Shipped in 0.1.0–0.2.1, fixed in 0.2.2. `TestMarkup` now checks tag balance and unique ids. Lesson: after touching `ui/index.html`, open each dialog by clicking, not by calling its function, and check its size.

## `./build.sh` rewrites `dist/` in place

If someone is running the app from `dist/WLH.app`, a rebuild replaces the files under the running process. Build test copies from a copy of the repo, or `go build -o` into a scratch directory, and never assume `dist/` is yours.

## Never test against the owner's running app

The real instance uses ports 7777, 80 and 443 and the data dir `~/.lokal`. Use the throwaway instance from `README.md`. Stop only processes you started.

## The update check must not use the GitHub API

`api.github.com` allows 60 unauthenticated requests per hour per IP and answers 403 after that. The app reads the `Location` header of `https://github.com/<repo>/releases/latest` instead. Do not poll the API from scripts either; you will lock the app out for an hour.

## The in-app updater needs a real `.app` bundle

`installUpdate` swaps the bundle the binary runs from and relaunches it. It is disabled for `go run` and for the `dev` version. To test it end to end, build a bundle stamped with an older version into a scratch directory and run it on the throwaway ports; expect the relaunched copy to start on its own.

## WKWebView loses flat 3D layers

On the board, dozens of `transform`ed elements lying a fraction of a pixel above the board plane were dropped or clipped by WebKit's depth sorting once anything animated. Everything that lies flat (module outlines, traces, glow, pins, small parts) is now drawn on one `<canvas>`; only the parts with height are DOM elements. Capacitors are stacks of parallel discs, not side faces, for the same reason. Chrome does not reproduce this, so a clean result in a browser proves nothing about the app window.

## Native `<select>` ignores CSS height in WKWebView

Selects are styled with `appearance: none` and a background arrow so they match inputs. The popup list itself stays native.

## Sites cannot use ports below 1024, or the app's own ports

macOS refuses them to a normal process, and 80/443 belong to the proxy. Validation rejects them on save; a site saved before that check keeps its bad port until edited.

## Unsigned builds and Gatekeeper

Releases are ad-hoc signed, not notarized. A downloaded copy must be allowed once in System Settings → Privacy & Security (right-click → Open no longer works on current macOS). In-app updates do not trigger this again. Real signing needs an Apple Developer ID and is not set up.

## Homebrew side effects

`brew install` may upgrade shared dependencies. Auto-cleanup is turned off for installs started from the app (`HOMEBREW_NO_INSTALL_CLEANUP=1`). The app never uninstalls a formula: they are shared with the rest of the system.

## Not verified yet

- MySQL: create, start and password change (not installed on the dev machine).
- The "Trust certificate" and "Add to /etc/hosts" buttons (they change system settings).
- Performance of the board with many projects; more than eight projects crowd the processor's pins.

## The DMG window layout is a committed Finder template

`assets/dmg/DS_Store` holds the installer window layout (size, icon positions, background reference) and `assets/dmg/background.tiff` the picture, rendered from `assets/dmg/background.svg`. `build.sh` only copies them, so CI needs no Finder. The template is tied to the volume name `WLH Installer` and to the path `.background/background.tiff`; change either and it must be regenerated.

To regenerate the picture: render the SVG at 660 and 1320 px wide with `rsvg-convert` and join them with `tiffutil -cathidpicheck`. To regenerate the layout: `assets/dmg/layout.sh path/to/WLH.app`. It drives Finder, so it runs only on a Mac with a logged-in desktop. Three things it works around: Finder silently saves nothing into an image with no free space; icon positions set before the toolbar has really gone are stored 36 px off, so the window is closed and reopened first; and the `.background` folder is visible to people who show hidden files, so it is parked below the window edge.

Verify without a screenshot: build, mount, and ask Finder for `position of item "WLH.app"` — it should read back 170, 190.

Other volumes with the same name make `disk "<name>"` in AppleScript ambiguous, which is why the volume is not called plain `WLH`; eject every other `WLH Installer` volume before running the script. Finder draws the file names itself, black in light mode and white in dark mode whatever the picture; the grey pills in the background sit where it puts them (about 75 px below the icon centre at icon size 112). The result can only be judged by eye on a mounted image.

## PHP sites: WLH is the web server, PHP-FPM per site

A site with `server: "php"` has no command and no port. WLH's HTTPS proxy serves its files itself and passes scripts over FastCGI (`server.go`) to a per-site `php-fpm -F -y <data>/php/<id>/fpm.conf` listening on a unix socket. One FPM per site is what lets each site have its own PHP version and ini values. `route()` decides file / script / 404 and never serves dot-files. Apache was tried first and dropped: nobody ships a relocatable httpd for macOS, so it could not be installed without Homebrew.

Keep the data dir path short: a unix socket path is limited to about 100 characters (`TestServePHP` uses `/tmp` for that reason).

## Runtimes are downloaded, not taken from the system

`runtimes.go`: PHP (static-php.dev, cli + fpm), Node.js (nodejs.org) and PostgreSQL (theseus-rs/postgresql-binaries) are downloaded into `<data>/runtimes/<formula>/` with `bin/` inside, so they look like a Homebrew `opt` directory and the rest of the code does not care which one it got. `optDir` prefers the own copy and falls back to Homebrew. Node and PostgreSQL archives are checked against the publisher's SHA-256; static-php.dev publishes no checksums. MySQL and Redis have no relocatable macOS builds and still go through Homebrew when it is present. The version list (`own`) is hard-coded; add new majors there.

Verified with real downloads on Apple Silicon (PHP 8.3, Node 22, PostgreSQL 17). The static PHP "bulk" build has `pdo_mysql`, `pgsql`, `sqlite3`, `redis`, `intl`, but no `pdo_pgsql` and no `pdo_sqlite`, and a static binary cannot load extra extensions. Fixing that means building PHP ourselves with static-php-cli.

## Project dependencies

`deps.go`: when a project has `composer.json` without `vendor/autoload.php`, or `package.json` with dependencies and no `node_modules`, the site shows a button that runs `composer install` / `npm install` with the site's own PHP or Node; output goes to the site log. `composer.phar` is downloaded once into `<data>/runtimes/` and checked against the published SHA-256.

## Notifications

`notify()` in `notices.go` is the one place for background events (site crashed, install finished, update found). It feeds the in-app toast stack (top right, `toast()` in `ui/js/core.js`, ids are timestamps so only events newer than page load show) and macOS Notification Center through `wlhNotify` in `tray_darwin.m`. `UNUserNotificationCenter` crashes without a bundle identifier, so the native call returns early outside the `.app` (headless runs, tests). Not verified: that an ad-hoc signed bundle is allowed to post, and the system permission prompt.

Composer is an "own" runtime too (`<data>/runtimes/composer/composer.phar`, pinned version, checked against `.sha256sum`); `COMPOSER_HOME` points into the data dir so it shares nothing with a system Composer.

## Runtime logos

`ui/js/logos.js` is generated: `tools/dotlogos.py <dir with svg>` rasterises the official logos (Simple Icons; MySQL and Composer from Devicon, saved as `mysql-dev.svg` / `composer-dev.svg`) into a grid where each digit is how full the cell is, and `chip()` in `ui/js/app.js` draws a dot per cell. The source SVGs are not in the repo. The CSS class is `.logo`; `.dots` is taken by the big dot-matrix number on the overview page.

## Runtimes screen, global PHP settings, site environment

- Settings → Runtimes is a grid of cards (one per kind) and a versions page per kind (`rtKind` in `ui/js/app.js`). The built-in `own` list in `runtimes.go` is only a fallback: `refreshOwn` asks the publishers for every version they ship for this machine, once per run, when the UI posts `/api/runtimes-refresh`. `loadFormulae` runs under `loadMu` — without it the slow startup Homebrew query overwrote the fresh list.
- Global PHP settings live in `<data>/php.ini` (same `key = value` lines as a site's `phpini`); `phpSettings` merges them, the site wins. FPM sites get them as `php_value`, command sites through `PHP_INI_SCAN_DIR=:<data>/php/<id>/conf.d` (the leading colon keeps PHP's own scan dir). A running site needs a restart.
- `Site.Env` is `NAME=value` lines appended to the process environment last, so it overrides `PATH`/`PORT` set by WLH.

## Notices, site tabs, project logos

- A notice has `src` (where from: "Сайт · name", "Среда · formula", "WLH"), `title` (what happened), `text` (detail) and `site` (id whose logs to open). For a failed dependency install the detail is the last output line matching `failRe`, not `exit status N`.
- The site page tabs "PHP" and "Окружение" are sections of the one site form (`form.dataset.sec`, CSS at the end of `ui/css/`), not separate forms: Save always posts the whole site. The new-site dialog shows only the main section.
- A project logo is either initials from the name in the project colour (`plogo` in `ui/js/app.js`) or an uploaded image, downscaled in the browser to a 96×96 PNG data URL and kept in `<data>/logos.json` (`logos` map, saved by `saveColors`).

## Site console and PHP extensions

- The Logs tab is a console: `POST /api/sites/{id}/run` runs a shell line in the site folder with `siteEnv` (the same environment the site process gets: runtime first in `PATH`, `<data>/bin` with a `composer` shim for the downloaded phar, PHP settings, site variables, `FORCE_COLOR=1`). One command per site at a time (`cmdBusy`), `run-stop` cancels it, stdin is closed so interactive tools exit. Output goes to the site log.
- The log is rendered line by line in `logRow` (`ui/js/pages/site.js`): ANSI SGR colours when the program emits them, otherwise highlighting by meaning. `proc.add` drops the PHP dev server's per-connection lines (`noiseRe`) — WLH's own port probe produced three of them every second.
- `POST /api/php-ext` runs `pecl install <ext>` for a PHP that ships `pecl` (Homebrew ones; the static builds WLH downloads cannot load extensions). It shares `streamInstall` and the install log with `brew install`. Needs `autoconf` on the machine. The user installed `redis` into Homebrew PHP 8.5 through this button, so the path works.
- PHP in Runtimes has three levels: kind page with tabs Versions / Settings (global `php.ini`), and a page per installed version (`rtVer`) listing loaded extensions (`GET /api/php-ext` runs `php -m`) plus what PECL offers (catalogue fetched once per run). `goRuntime(formula)` jumps there from anywhere; the runtime tag next to a site name is a button that calls it.

## One form, two homes

`editForm` and `dbForm` each live either in their dialog (new item) or in `#siteSettings` (the item's page), and `replaceChildren` takes the other one out of the document. `fillEdit`/`fillDb` look fields up with `getElementById`, so attach the form first, then fill it — the reverse order threw after visiting a database page and left the wrong form on a site page. On the page the form is a two-column grid from 1000px up (`#siteSettings form`); in the dialog it stays one column.

## Board is a motherboard

The user tried a radial ("Frostpunk") layout and rejected it: the board must read as a real motherboard. `buildWorld` (`ui/js/scene.js`): top band holds the WLH chip in a socket (top left), four RAM slots, an M.2 drive, chipset, VRM, ports — drawn flat on the canvas in `drawBg`, except the RAM sticks and the drive, which are `.b.hw` DOM boxes like the chips (`art.hwNodes`; `--f` is the lit share, set in `paint`); project modules are rectangles in a grid below and to the right. Modules start at the left edge, right under the chip (the user asked why a corridor was left empty there). Routing (`routes` in `buildWorld`) is planar by construction: first-row nets drop from a bottom pin to a channel level above the row and run left or right to the module (the farther the module, the higher its level); lower-row nets take the leftmost pins, run left above that channel to the board's left margin, go down it and enter their row from the left. Inside a module: trunk, row buses, a stub per part, a solder pad at each junction (`zone.pads`). If you change the order of pins or levels, re-check for crossings.

Everything standing on the board is a DOM box (`fix(...)` in `buildWorld`): chipset, battery, VRM capacitors and chokes, edge ports, power and M.2 connectors, and the first 48 decor resistors (the rest stay flat pads — hundreds of 3D boxes are not worth it). Only what is flat on a real board stays on the canvas: traces, pads, vias, silkscreen, slots, holes.

Real load: `GET /api/load` (`sysload_darwin.go`, Mach calls, no external programs) gives CPU, memory and disk as 0..1. `scene.js` polls it every 2 s only while the overview is open and draws it in `paint`: chip glow, RAM slots filling one after another, drive bar, percentages. It is deliberately not part of `/api/state` — state changes re-render every page.

## Brand book is the source of truth for look

`docs/brand.html` defines the tokens (colours, three radii 99/20/8, glass, dot grid, type voices, motion, copy tone). `ui/css/` and `docs/index.html` copy those values by hand — change the brand book first, then both. Glass (`--glass`, `--glass-deep`, `--blur`) is used on the app nav, `.page`, dialogs and toasts and on the site header; it has only been checked in Chromium, not in the WKWebView window over the 3D scene.

## Mail catcher (`mail.go`)

A built-in SMTP server on `127.0.0.1:1025` (port in `<data>/mail.json`) accepts any sender, recipient and login and never relays. Messages are `<data>/mail/<id>.eml` (id = base36 nanoseconds of arrival, so it sorts by time); `<id>.seen` marks a read one; only the newest 300 are kept. Mail state has its own lock `mailMu` — never take it while holding `mu` (`storeMail` takes `mu` after releasing `mailMu` to call `notify`).

- A message is someone else's HTML. It is served from `/api/mail/{id}/html` with a `Content-Security-Policy: sandbox` header and shown in an iframe **without** the `sandbox` attribute: with the attribute Chromium sends `Origin: null` and the API's origin check answers 403.
- The page (`ui/js/pages/mail.js`) redraws only when its own key changes, otherwise every state poll would reload the iframe.
- Charsets: UTF-8 and Latin-1 only (no `golang.org/x/text`). No relay to a real SMTP server, no STARTTLS.
- A notice whose `site` is `mail:<id>` gets an "Open message" button instead of "Open logs".
- Mail login/password (`mail.json` `User`/`Pass`) are optional: empty means any login is accepted; set means `MAIL FROM` is refused until `AUTH PLAIN`/`LOGIN` matches.

## Notifications: in the window when it is open, in macOS when it is not

The rule the user asked for: window on screen → in-app toast only; window hidden or another app in front → macOS banner only. macOS already stays silent for the frontmost app; the `willPresentNotification` delegate in `WLHTray` (`tray_darwin.m`) adds the one missing case — app frontmost but window closed to the tray → banner. A refused permission is logged with `NSLog("WLH: уведомления macOS не разрешены…")`; whether macOS grants it to the ad-hoc signed build has not been seen by an agent. In-app toasts sit at `top: 12px` when `#status` is empty (`body.clear`), otherwise below the header buttons.

The `.page` panel has no max-width on purpose: its edges must stay on the same lines as the logo and the header buttons (28px from the window edges).

## Sites and databases live inside a project page

There are no "Sites" / "Databases" pages any more: `#projects` is a grid of cards, `#project/<name>` is the project page (dot-matrix title, logo tile, tables built from `siteRow` / `dbRow`, tab "Environment"); `#sites` and `#dbs` redirect to `#projects`. Use `projHash(name)` for links back.

A project carries shared settings in `<data>/projects.json` (`projConf`, type `projSet`): env lines and PHP ini lines. Precedence is global `php.ini` < project < site for PHP, project < site for env (`phpSettings`, `siteEnv`). They apply on the next start of a site, nothing restarts by itself. A site with an empty `Project` belongs to the project named `tr("Общий")` — `projOf` handles that.

## Repository layout

The code was one flat `package main` until v0.5.0 and was then split by area; older notes here name files without a folder — find them with this map.

- `cmd/wlh/main.go` — wiring only: init data, start proxy and sites, serve the API, open the window.
- `internal/core` — the leaf everyone imports: `Mu` (the one lock for all mutable state), startup settings (`settings.go`: data dir, ports, the `/etc/hosts` "remember" flag), `Site` and `Sites`, projects (`project.go`), `Proc`/`Procs` and logs, `Tr` and languages (`i18n.go`), `Notify`, JSON `Reply`/`Fail`. It imports only `ui`.
- `internal/runtimes` (was `runtimes.go`) → `internal/php` (was `server.go`: `server.go`, `fcgi.go`, `fpm.go`, `settings.go`) → `internal/sites` (was `process.go`, `console.go`, `deps.go`, `env.go`, plus `validate.go` from `site.go`).
- `internal/db` (was `database.go`), `internal/web` (was `cert.go`, `proxy.go`; `hosts.go`), `internal/mail` (was `mail.go`), `internal/update`, `internal/macos` (was `tray_darwin.*`, `sysload_darwin.go`), `internal/api` (was `api*.go`; `ui.go` serves the interface and `/lang.js`).
- `ui/` — the embedded interface (`embed.go`), styles split by area in `ui/css/` and linked in cascade order from `index.html`: keep that order when adding a file.
- `assets/` — icons and `assets/dmg/`; `docs/` — the Pages site, its pictures are `docs/screenshots/<lang>/` (shared with the README, swapped by language in `setLang`).

Rules that keep it compiling: imports go one way (`core` ← `runtimes` ← `php` ← `sites`; `api` and `cmd/wlh` may import anything; nothing imports `api`). `core` reaches the macOS layer through hooks set in `internal/macos` `init` (`core.OnNotice`, `core.OnLang`) — add a hook instead of importing upward. The version is stamped with `-X github.com/Programator63/WLH/internal/core.Version=…` (`build.sh`). `ui/ui_test.go` collects translation keys from `Tr("…")` in `cmd/wlh` and `internal/*`, so keep calling it with a string literal. `.gitignore` anchors `/wlh` and `/lokal` on purpose: an unanchored `wlh` would ignore `cmd/wlh`.

Known and not fixed: a console command on a site that uses a WLH-downloaded PHP does not see the PHP settings (`php -r 'echo ini_get("memory_limit")'` prints the default, `php_ini_scanned_files()` is empty); it behaved the same before the split.
