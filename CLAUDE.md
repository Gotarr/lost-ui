# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

Lost UI is a desktop app for EVE Online. It copies client settings files (`core_char_<id>.dat` for characters, `core_user_<id>.dat` for accounts — window positions, overview, keybinds, etc.) from one character/account to many others, with automatic zip backups, restore, cross-profile import, and account↔character linking.

It is written in **Go + Fyne** (look modeled on EVE Buddy: dark theme, sidebar navigation, portrait cards). It replaced an earlier Electron + Angular 9 version, which is still in git history.

## Commands

Fyne needs CGO, so a C compiler must be on `PATH` (on Windows: WinLibs MinGW-GCC, installed via winget `BrechtSanders.WinLibs.POSIX.UCRT`).

- `go build -o lostui.exe .` — dev build (shows version "dev")
- `go test ./...` — tests; single test: `go test ./internal/eve -run TestCopyBackupRestore`
- `go vet ./...`
- `.\scripts\release.ps1 [-Version x.y.z]` — Windows release build into `dist\` via `fyne package --release` (needs `go install fyne.io/tools/cmd/fyne@v1.7.5`). App name, ID, icon (`Icon.png`) and default version live in `FyneApp.toml`; `fyne package` bumps its `Build` number on every run. The UI shows the FyneApp.toml version only in release builds (`Metadata().Release`).
- Releases: pushing a `v*` tag runs `.github/workflows/release.yml`, which builds Windows (exe) and macOS (arm64 `.app` zip) and attaches them to a GitHub release. Running it manually (`gh workflow run release.yml -R Gotarr/lost-ui`) only builds the packages (version from FyneApp.toml) and skips the release job — use that to test workflow changes. Keep the action versions current (they must run on the Node 24 Actions runtime).
- CI: `.github/workflows/ci.yml` runs vet, tests and a build on Windows for pushes to master and all PRs. Dependabot (`.github/dependabot.yml`) opens weekly grouped PRs for GitHub Actions and Go modules (including indirect ones).

To run against test data instead of the real EVE folder on Windows, set `LOCALAPPDATA` to a folder containing `CCP/EVE/<server>/settings_*/` with copies of `.dat` files. **Never test write operations against the real `%LOCALAPPDATA%\CCP\EVE`.**

## Architecture

- **`internal/eve`** — all filesystem logic, no UI. `Store` = base folder (`%LOCALAPPDATA%\CCP\EVE` on Windows, a wine path on macOS, unsupported on Linux); server folders match `_tq_`/`_sisi_`; `Profile` = one `settings*` folder. Copy, import (UI: "Load") and `SaveTo` always zip the files they overwrite into `<profile>/backups/<prefix>_<YYYYMMDD-HHMMSS UTC>.zip` first; prefixes are four letters (`char`, `user`, `alls`, `impt`, `save`) because `backupRe` and the old Electron version expect that. The EVE launcher no longer offers profile selection, so the client always uses `settings_Default`; other `settings_*` folders are only storage that the Save page writes to (`Store.CreateProfile`, `Profile.SaveTo`) and the Load page copies back from. Backup names, and the JSON layout of `<base>/lostui.conf` (`[{accId, charIds}]`), are compatible with the old Electron version — keep them that way so existing backups and links keep working. Restore only extracts entries that match the `core_(char|user)_<digits>.dat` pattern.
- **`internal/esi`** — character names via ESI `POST /universe/names/` (batched, falls back to per-ID on error because ESI rejects a whole batch for one invalid ID) and portraits from `images.evetech.net`; both cached in memory.
- **`internal/ui`** — Fyne UI. `ui` holds the current profile plus loaded files, names and links; `reload()` rereads disk and calls `refresh()` on every page (`copyPage` for characters and accounts, `backupPage`, `savePage`, `importPage` shown as "Load", `linkPage`). Network lookups run in goroutines and must update widgets through `fyne.Do`. The theme is forced to the dark variant.
- Account linking works by matching the most recently modified `core_user_*.dat` (the account the user last logged out of) to the chosen characters.
