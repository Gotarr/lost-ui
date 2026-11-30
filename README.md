# Lost UI

Lost UI copies EVE Online client settings — window positions, overview, drone groups, keybinds, chat setup and everything else EVE keeps in its `core_char_*.dat` and `core_user_*.dat` files — from one character or account to as many others as you like.

## Features

- **Copy** character or account settings from one source to any number of targets.
- **Copy both at once**: when characters are linked to their account, copying a character also copies the account settings to the targets' accounts.
- **Automatic backups**: every copy and load first zips the files it is about to overwrite into the profile's `backups` folder.
- **Restore** any backup with one click (after a confirmation).
- **Save** settings into extra folders (for example `settings_PvP`) to keep different setups, and **load** them back later. EVE itself always uses `settings_Default`, so loading copies the files back there, after a backup.
- **Link** up to three characters to their account: pick them in Lost UI, log in to that account in EVE and log out again, then click *Link to last used account*.
- Character names and portraits come from the public EVE ESI API.

Backups and links (`lostui.conf`) are compatible with the earlier Electron version of Lost UI.

## Download

Get the latest build from the [releases page](https://github.com/Gotarr/lost-ui/releases/latest):

- **Windows**: `LostUI-<version>-windows-amd64.exe` — a single file, no install needed.
- **macOS** (Apple Silicon): `LostUI-<version>-macos-arm64.zip`. The app is not signed, so open it the first time with right-click → *Open*.

Close the EVE client before copying, loading or restoring settings, otherwise EVE may overwrite them when it exits.

## Building from source

You need [Go](https://go.dev/dl/) (version from `go.mod`) and a C compiler, because the Fyne UI toolkit uses CGO. On Windows:

```powershell
winget install GoLang.Go BrechtSanders.WinLibs.POSIX.UCRT
```

Then:

```powershell
go test ./...
go build -o lostui.exe .
```

### Release build

```powershell
go install fyne.io/tools/cmd/fyne@v1.7.5
.\scripts\release.ps1 -Version 1.2.3
```

This writes `dist\LostUI-1.2.3-windows-amd64.exe` with icon, version info and no console window.

To publish a release, push a tag such as `v1.2.3`. The GitHub Actions workflow builds the Windows and macOS packages and attaches them to a new GitHub release.

## Credits

Lost UI was created by Akaash Suresh ([CurryFurious](https://github.com/CurryFurious/lost-ui)) as an Electron/Angular app. This version is a rewrite in Go with [Fyne](https://fyne.io).
