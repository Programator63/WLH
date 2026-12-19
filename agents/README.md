# Notes for AI agents

This folder is shared working memory for any AI agent (and any human) that works on WLH. It is written in English. The user-facing docs are `README.md` and `README.ru.md`; do not duplicate them here.

## Files

| File | What goes in it |
|---|---|
| `README.md` | This file: how to work in the repo, and the rules of this folder. |
| `gotchas.md` | Things that broke or cost time, with the cause and the fix. Read before you touch the area. |
| `log.md` | Append-only journal: one short entry per working session. |

Add a new file when a topic outgrows a section (for example `signing.md`). Link it from the table above.

## Rules of this folder

- English only, plain sentences, no filler.
- Write what the code and git history do not already say: why a decision was made, what was tried and failed, what is still unverified.
- Say how you know. "Verified by running X" and "assumed, not checked" are different facts; label them.
- Never write secrets, tokens, passwords, personal data, or paths that contain a user name.
- Do not rewrite another agent's entry. If it is wrong, add a dated correction under it; delete only what is proven false.
- `log.md` is append-only, newest entry at the bottom. Keep an entry under ten lines.

## Project in one paragraph

WLH is a macOS app that runs local sites, bots and databases behind an HTTPS proxy with a local CA. Go packages by area under `internal/` wired together in `cmd/wlh` (map in `gotchas.md`, "Repository layout"), a native WKWebView window via cgo, and a no-build web UI in `ui/` that is embedded into the binary. The code map is in the "For developers" section of `README.md`.

## Working in the repo

- Check: `go vet ./... && go test ./...`. The tests also lint the HTML (balanced tags, unique ids) and the translations.
- The UI is embedded with `go:embed`, so rebuild the binary to see any change in `ui/`.
- Run a throwaway instance that touches nothing real (own ports, own data dir, no window):

  ```bash
  LOKAL_HEADLESS=1 LOKAL_UI_PORT=7788 LOKAL_HTTP_PORT=8080 LOKAL_HTTPS_PORT=8443 LOKAL_DATA=/tmp/wlh-dev go run ./cmd/wlh
  ```

  Then open `http://127.0.0.1:7788`. Stop it by its own process id.
- Package build: `./build.sh <version>` writes `dist/WLH.app`, `dist/WLH.dmg`, `dist/WLH-macos.zip`.
- Release: push a tag `vX.Y.Z`; GitHub Actions builds and publishes it.

## Conventions

- The source language of the UI is Russian, and the Russian string is the translation key. Wrap new strings in `tr("…")` (Go), `tr('…')` (JS) or `T(@"…")` (Objective-C) and add them to every `ui/lang/*.json`; `go test` fails otherwise.
- Code comments are in Russian, matching the existing code.
- No new dependencies and no JS build step without asking the owner.
- Commit, push and tag only when the owner asks. Commit messages are in Russian and carry no tool or assistant attribution.
- The data directory is still `~/.lokal` and the env vars are still `LOKAL_*` (the project was first called Lokal). Renaming them would orphan existing installs.
