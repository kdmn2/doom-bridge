<p align="center"><img src="assets/logo.png" alt="doom-bridge logo" width="96" height="96"></p>

# doom-bridge

Small companion app for the Steam Deck. It pulls the collections you choose from a
[Doom WAD Manager](https://github.com/kdmn2/doom-wad-manager) server and registers each map as a
couch-doom preset, so [couch-doom](https://github.com/KrisEnigma/couch-doom) lists
it. Nothing in couch-doom or the server is modified.

```
Doom WAD Manager  --/api/v1 (read-only)-->  doom-bridge  --writes-->  launchers/*.json  -->  couch-doom
                                                  |                    descriptions.json
                                                  +--downloads--> ~/Games/doom-bridge/releases/<id>/
```

## Use

```bash
scripts/build-linux.sh ./cmd/doom-bridge   # needs Docker; builds dist/doom-bridge for SteamOS (glibc 2.34+)
./doom-bridge          # opens the window (add it to Steam as a non-Steam game for Game Mode)
./doom-bridge web      # same screen as a local web page for a desktop browser
./doom-bridge sync     # headless: re-sync the collections chosen last time
./doom-bridge play     # headless: sync saves, run couch-doom, sync saves again
```

First run: open **Settings** in the window and enter the server URL and the read-only API
token. Then open **Source ports** and press Scan.

Settings live in `~/.config/doom-bridge/config.json` (mode 0600, holds the token); sync
state in `~/.local/share/doom-bridge/state.json`.

## Updates

On start the window checks the latest GitHub release of `kdmn2/doom-bridge`; if it is newer than
the running build it shows a banner with **Update** / **Later**. Update downloads the
`doom-bridge-linux-amd64` asset, verifies its SHA-256 against the release's digest, replaces the
binary in place and restarts. A copy started from the AppImage (`doom-bridge-x86_64.AppImage`, attached
to every release for double-click use) updates the AppImage file itself from the matching asset.
Builds without a version (`dev`, the default) never check.
Publish a version with `scripts/release.sh v1.2.3` (needs `gh` and Docker; the repo must be public).

## couch-doom and saves

- doom-bridge looks for the couch-doom program (in `~/Apps`, `~/Games`, `~/Documents`,
  `~/.local/bin`, PATH) and, if found, shows **Open couch-doom**, which runs it and returns afterwards; it hands the window over to
  afterwards. A downloaded couch-doom build reads `descriptions.json` from a `state/` folder beside its
  program, so that folder is used automatically; a sync warns if the configured folder differs.
- Each package gets its own save folder per source port, `<library>/saves/<package id>/<port>` by default. The **Saves folder** setting moves it, e.g. `~/Documents/games/doom/saves/<package>/<port>`: `~` is your home folder, `<package>` the package id and `<port>` the source port; a folder without placeholders gets `<package>/<port>` appended (set per
  preset as DoomRunner's save folder), so maps no longer overwrite each other's saves and ports, whose
  save formats are incompatible, do not mix theirs. Untick the option in Settings to
  keep the old shared folder. Existing saves are not moved.

## Saves sync

Needs the server's saves API (set `DWM_SAVES_TOKEN_FILE` there; the token is shown on its API page).
Put the token and this device's name in Settings, then use **Sync saves** or `doom-bridge saves`.

- Syncs each package's save folder (per source port) and each port's `*.ini` / `*.cfg` config files.
- Files are stored per device. A change on one side is copied to the other; **nothing is deleted** on
  the server, and a file removed here stays on the server and is not downloaded again.
- If a file changed on both sides, your file is kept and the server's copy is saved beside it as
  `<name>.conflict-<device>-<time>`. Delete that copy to keep your file (it is then uploaded), or
  replace your file with it to take the server's.
- **Pull** (or `doom-bridge saves pull <device>`) copies another device's files here; your own differing
  files are kept as `<name>.before-pull-<time>`.
- Close the game before syncing; the bridge does not check whether a port is running.

## Source ports and couch-doom launchers

doom-bridge no longer uses DoomRunnerPlus. It keeps its own presets file,
`<download folder>/launchers/doom-bridge.json` (DoomRunner's format, which couch-doom reads), plus one
file per source port, `<download folder>/launchers/<port>.json`, in which the synced presets launch with
that port. All of them are listed in the `[added_launchers]` section of couch-doom's `state/settings.ini`
(other lines are kept, `settings.ini.bridge-bak` holds the previous version), so **Choose launcher** in
couch-doom shows one row per port; couch-doom labels each "DoomRunner" and the file name under it says which
port. They are rebuilt at every sync. Close couch-doom first; it rewrites its settings on exit.

- **Source ports** screen (Settings): scan this device, add a program by path, choose its family, tick which
  ports get their own couch-doom launcher (unticked ports' `.json` files are deleted; **Apply now** does it
  immediately), and give it extra arguments, environment variables and a compatibility mode. Only
  programs that exist and are executable are listed and used; scanning also drops entries that are gone
  and ignores data files (`.ini`, `.pk3`, ...) on file systems that mark everything executable.
- **IWAD folder** setting: the folder with DOOM2.WAD and friends.
- **Launch settings** screen: launch prefix (for example `gamemoderun`), extra arguments and
  environment, resolution and display, frame-rate counter, pistol start, fast/respawning monsters,
  cheats, and audio switches. Empty or unticked means "keep what is already there". couch-doom
  ignores gamescope, fullscreen and vsync.
- **One-time import** copies ports, IWAD folder and presets from a DoomRunnerPlus `options.json` (it must
  store absolute paths). Your own presets stay in the file; doom-bridge only manages the presets it syncs.

## What a sync does

1. Reads the chosen collections and each package's latest release (the one an admin selected
   on the server; packages without one are skipped with a warning).
2. Fetches the release manifest and downloads every file in the server's load order into
   `<library>/releases/<releaseId>/`. Files resume, and are checked for size and SHA-256 before
   they appear under their final name.
3. Uses the engine named in Settings (blank: a ZDoom-family port that looks like a Doom port, else the first ZDoom-family one) 
4. Finds the commercial IWAD the release needs by SHA-256 in the IWAD folder
   (it is never downloaded). Redistributable IWADs are downloaded.
5. Replaces only the presets under its own separators in `doom-bridge.json` (one `--- <collection name> ---` group per synced collection; a package in several collections goes under the first one selected)
   (unknown keys elsewhere in the file are preserved; the three newest backups are kept as
   `doom-bridge.json.bridge-*.bak`). A package that fails transiently keeps its previous preset.
6. Writes title, author and description for each map into couch-doom's `descriptions.json`
   (other entries in that file are left alone).

Unticking a collection removes its presets on the next sync; downloaded files are removed only
if you tick "also delete downloaded files".

## Layout

`internal/dwm` API client, `internal/fetch` verified downloads, `internal/runner` options.json
editing, `internal/couchdoom` descriptions.json, `internal/syncer` the orchestration,
`internal/ui` the local page. Tests use a fake server: `go test ./...`.

## Playing with automatic saves sync

In the window, **Open couch-doom** runs couch-doom and returns to Doom Bridge when you close it;
the new window checks the saves again (and syncs them, if "Sync saves automatically" is ticked).

Without the window, `doom-bridge play` syncs the saves, runs couch-doom, and syncs again after it
closes. A failed sync never blocks the game. To start it from Steam, add `doom-bridge` as a
non-Steam game with the launch option `play`, or use a script:

```sh
#!/bin/sh
# doom-play.sh: change the path to where doom-bridge lives
exec "$HOME/Applications/doom-bridge-x86_64.AppImage" play
```

Closing the game through Steam's "Exit game" stops the whole script, so the second sync does not
run then; quit from couch-doom's menu instead.

## Interface size

The window's text and controls follow its size: 1280x800 (the Deck) is the reference, larger
screens get proportionally larger controls. Adjust with "Interface size in %" in Settings, or set
`DOOM_BRIDGE_SCALE` to a fixed factor. In Game Mode on an external screen, also set the game's
resolution in Steam to "Native", otherwise Steam upscales a 1280x800 picture.

## Not yet verified

- Against a live server and couch-doom on a Deck. The preset format is tested against a real
  DoomRunnerPlus 2.0.5 `options.json` from a Deck (`internal/runner/testdata`).
- couch-doom's `state/` location for a packaged Linux build (set it in Settings).

### Safer, automatic saves sync

- Saves are not synced while a configured source port is running (GUI and `doom-bridge saves`); close the game first.
- Settings has "Sync saves automatically when Doom Bridge opens". Closing couch-doom brings the bridge back, which is when your latest saves go up.
- The main screen lists the devices on the server with their file counts and last upload time, to help choosing a device to pull from.
