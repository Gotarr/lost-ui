# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

Lost UI is a desktop app for EVE Online. It copies client settings files (`core_char_<id>.dat` for characters, `core_user_<id>.dat` for accounts — window positions, overview, keybinds, etc.) from one character/account to many others, with automatic zip backups, restore, cross-profile import, and account↔character linking.

It is written in **Go + Fyne** (look modeled on EVE Buddy: dark theme, sidebar navigation, portrait cards). It replaced an earlier Electron + Angular 9 version, which is still in git history.

## Commands

Fyne needs CGO, so a C compiler must be on `PATH` (on Windows: WinLibs MinGW-GCC, installed via winget `BrechtSanders.WinLibs.POSIX.UCRT`).

- `go build -o lostui.exe .` — build (add `-ldflags "-H=windowsgui -X main.version=1.0.0"` for a release build without a console window)
- `go test ./...` — tests; single test: `go test ./internal/eve -run TestCopyBackupRestore`
- `go vet ./...`

To run against test data instead of the real EVE folder on Windows, set `LOCALAPPDATA` to a folder containing `CCP/EVE/<server>/settings_*/` with copies of `.dat` files. **Never test write operations against the real `%LOCALAPPDATA%\CCP\EVE`.**

## Architecture

- **`internal/eve`** — all filesystem logic, no UI. `Store` = base folder (`%LOCALAPPDATA%\CCP\EVE` on Windows, a wine path on macOS, unsupported on Linux); server folders match `_tq_`/`_sisi_`; `Profile` = one `settings*` folder. Copy operations always zip the overwritten targets into `<profile>/backups/<char|user|alls>_<YYYYMMDD-HHMMSS UTC>.zip` first. Backup names, and the JSON layout of `<base>/lostui.conf` (`[{accId, charIds}]`), are compatible with the old Electron version — keep them that way so existing backups and links keep working. Restore only extracts entries that match the `core_(char|user)_<digits>.dat` pattern.
- **`internal/esi`** — character names via ESI `POST /universe/names/` (batched, falls back to per-ID on error because ESI rejects a whole batch for one invalid ID) and portraits from `images.evetech.net`; both cached in memory.
- **`internal/ui`** — Fyne UI. `ui` holds the current profile plus loaded files, names and links; `reload()` rereads disk and calls `refresh()` on every page (`copyPage` for characters and accounts, `backupPage`, `importPage`, `linkPage`). Network lookups run in goroutines and must update widgets through `fyne.Do`. The theme is forced to the dark variant.
- Account linking works by matching the most recently modified `core_user_*.dat` (the account the user last logged out of) to the chosen characters.
