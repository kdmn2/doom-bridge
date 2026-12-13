# doom-bridge

Small companion app for the Steam Deck. It pulls the collections you choose from a
[Doom WAD Manager](https://github.com/kdmn2/doom-wad-manager) server and registers each map as a
DoomRunnerPlus preset, so [couch-doom](https://github.com/KrisEnigma/couch-doom) lists
it. Nothing in couch-doom, DoomRunnerPlus or the server is modified.

```
Doom WAD Manager  --/api/v1 (read-only)-->  doom-bridge  --writes-->  options.json  -->  couch-doom
                                                  |                    descriptions.json
                                                  +--downloads--> ~/Games/doom-bridge/releases/<id>/
```

## Use

```bash
scripts/build-linux.sh ./cmd/doom-bridge   # needs Docker; builds dist/doom-bridge for SteamOS (glibc 2.34+)
./doom-bridge          # opens the window (add it to Steam as a non-Steam game for Game Mode)
./doom-bridge web      # same screen as a local web page for a desktop browser
./doom-bridge sync     # headless: re-sync the collections chosen last time
```

First run: open **Settings** in the window and enter the server URL and the read-only API
token. Close DoomRunnerPlus before syncing; it rewrites `options.json` from memory when it exits,
so doom-bridge refuses to run while it is open.

Settings live in `~/.config/doom-bridge/config.json` (mode 0600, holds the token); sync
state in `~/.local/share/doom-bridge/state.json`.

## Updates

On start the window checks the latest GitHub release of `kdmn2/doom-bridge`; if it is newer than
the running build it shows a banner with **Update** / **Later**. Update downloads the
`doom-bridge-linux-amd64` asset, verifies its SHA-256 against the release's digest, replaces the
binary in place and restarts. Builds without a version (`dev`, the default) never check.
Publish a version with `scripts/release.sh v1.2.3` (needs `gh` and Docker; the repo must be public).

## couch-doom and saves

- doom-bridge looks for the couch-doom program (in `~/Apps`, `~/Games`, `~/Documents`,
  `~/.local/bin`, PATH) and, if found, shows **Open couch-doom**, which hands the window over to
  it. A downloaded couch-doom build reads `descriptions.json` from a `state/` folder beside its
  program, so that folder is used automatically; a sync warns if the configured folder differs.
- Each package gets its own save folder, `<library>/saves/<package id>` (set per preset as DoomRunner's
  save folder), so maps no longer overwrite each other's saves. Untick the option in Settings to
  keep the old shared folder. Existing saves are not moved.

## Choosing the source port from couch-doom

couch-doom only looks for `options.json` in a few fixed places and lists anything else that is in
`[added_launchers]` of its `state/settings.ini`. With **List each source port as a launcher in
couch-doom** ticked in Settings (or the **Create launcher entries now** button), doom-bridge writes
`<download folder>/launchers/<port>.json` for every installed engine in DoomRunnerPlus. Each is a copy of
your `options.json` in which the doom-bridge presets launch with that port; your own presets are left as
they are. The copies are listed in that `[added_launchers]` section (other lines of the file are kept, and
`settings.ini.bridge-bak` holds the previous version), so **Choose launcher** in couch-doom shows one row per
port (couch-doom labels each "DoomRunner"; the file name under it, e.g. `.../launchers/uzdoom.json`, says which port). The copies are rebuilt at every sync. Close couch-doom first; it rewrites its settings on exit. DoomRunnerPlus has to store absolute paths.

## Without DoomRunnerPlus (standalone mode)

Tick **Don't use DoomRunnerPlus** in Settings. doom-bridge then keeps its own presets file,
`<download folder>/launchers/doom-bridge.json`, in DoomRunner's format, and never reads or
writes DoomRunnerPlus's `options.json` (so "close DoomRunnerPlus first" no longer applies).
couch-doom lists the file under Choose launcher together with one file per source port.

- **Import** copies your ports, IWAD folder and presets from DoomRunnerPlus once. Presets you made
  there stay in the file; editing them needs DoomRunner(Plus) or a text editor, since doom-bridge
  only manages the presets it syncs.
- **Source ports** screen: scan this device, add a program by path, choose its family, hide it from
  couch-doom, and give it extra arguments, environment variables and a compatibility mode.
- **IWAD folder** setting: the folder with DOOM2.WAD and friends.
- **Launch settings** screen: launch prefix (for example `gamemoderun`), extra arguments and
  environment, resolution and display, frame-rate counter, pistol start, fast/respawning monsters,
  cheats, and audio switches. Empty or unticked means "keep what is already there". They are
  written into the launcher files (in standalone mode also into the base file). couch-doom only
  honours these; gamescope, fullscreen and vsync from DoomRunnerPlus are ignored by it.

## What a sync does

1. Reads the chosen collections and each package's latest release (the one an admin selected
   on the server; packages without one are skipped with a warning).
2. Fetches the release manifest and downloads every file in the server's load order into
   `<library>/releases/<releaseId>/`. Files resume, and are checked for size and SHA-256 before
   they appear under their final name.
3. Uses the engine named in Settings (blank: DoomRunnerPlus's default engine, else the first ZDoom-family one) and copies the gamescope setting from your first own preset.
4. Finds the commercial IWAD the release needs by SHA-256 among DoomRunnerPlus's own IWADs
   (it is never downloaded). Redistributable IWADs are downloaded.
5. Replaces only the presets under its own separators in `options.json` (one `--- <collection name> ---` group per synced collection; a package in several collections goes under the first one selected)
   (unknown keys elsewhere in the file are preserved; the three newest backups are kept as
   `options.json.bridge-*.bak`). A package that fails transiently keeps its previous preset.
6. Writes title, author and description for each map into couch-doom's `descriptions.json`
   (other entries in that file are left alone).

Unticking a collection removes its presets on the next sync; downloaded files are removed only
if you tick "also delete downloaded files".

## Layout

`internal/dwm` API client, `internal/fetch` verified downloads, `internal/runner` options.json
editing, `internal/couchdoom` descriptions.json, `internal/syncer` the orchestration,
`internal/ui` the local page. Tests use a fake server: `go test ./...`.

## Not yet verified

- Against a live server and couch-doom on a Deck. The preset format is tested against a real
  DoomRunnerPlus 2.0.5 `options.json` from a Deck (`internal/runner/testdata`).
- couch-doom's `state/` location for a packaged Linux build (set it in Settings).
