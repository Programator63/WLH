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

`dmg/DS_Store` holds the installer window layout (size, icon positions, background reference) and `dmg/background.tiff` the picture, rendered from `dmg/background.svg`. `build.sh` only copies them, so CI needs no Finder. The template is tied to the volume name `WLH Installer` and to the path `.background/background.tiff`; change either and it must be regenerated.

To regenerate the picture: render the SVG at 660 and 1320 px wide with `rsvg-convert` and join them with `tiffutil -cathidpicheck`. To regenerate the layout: `dmg/layout.sh path/to/WLH.app`. It drives Finder, so it runs only on a Mac with a logged-in desktop. Three things it works around: Finder silently saves nothing into an image with no free space; icon positions set before the toolbar has really gone are stored 36 px off, so the window is closed and reopened first; and the `.background` folder is visible to people who show hidden files, so it is parked below the window edge.

Verify without a screenshot: build, mount, and ask Finder for `position of item "WLH.app"` — it should read back 170, 190.

Other volumes with the same name make `disk "<name>"` in AppleScript ambiguous, which is why the volume is not called plain `WLH`; eject every other `WLH Installer` volume before running the script. Finder draws the file names itself, black in light mode and white in dark mode whatever the picture; the grey pills in the background sit where it puts them (about 75 px below the icon centre at icon size 112). The result can only be judged by eye on a mounted image.
