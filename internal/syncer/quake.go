package syncer

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"doom-bridge/internal/dwm"
	"doom-bridge/internal/fetch"
	"doom-bridge/internal/fsutil"
	"doom-bridge/internal/quake"
	"doom-bridge/internal/quakeinstall"
	"doom-bridge/internal/state"
)

type quakePlan struct {
	pkg      *dwm.Package
	manifest *dwm.Manifest
	base     quake.BaseGame
}

// SyncQuake installs the selected collections' Quake packages, each as a gamedir of the Quake
// base folder, where Quake ports and couch-quake find them. Doom packages are left to Sync.
func SyncQuake(ctx context.Context, d Deps, selected []string) (*Result, error) {
	if d.Cfg.ServerURL == "" || d.Cfg.Token == "" {
		return nil, errors.New("server URL and token are not set")
	}
	basedir := d.Cfg.Quake.BaseDir
	if basedir == "" {
		return nil, errors.New("the Quake base folder is not set (Settings, in Quake mode)")
	}
	if !quake.IsBaseDir(basedir) {
		return nil, fmt.Errorf("%s is not a Quake base folder: it has no id1/pak0.pak", basedir)
	}
	if d.State.Quake == nil {
		d.State.Quake = map[string]state.QuakePackage{}
	}
	res := &Result{}
	warn := func(format string, a ...any) {
		msg := fmt.Sprintf(format, a...)
		res.Warnings = append(res.Warnings, msg)
		d.logf("Warning: %s", msg)
	}
	pkgIDs, _, err := selectedPackages(ctx, d, selected, warn)
	if err != nil {
		return nil, err
	}

	// Phase 1: metadata, base games, and gamedirs that would clash.
	bases := &quake.BaseGames{BaseDir: basedir}
	plans := map[string]*quakePlan{}
	var quakeIDs []string
	gamedirOwner := map[string]string{} // lower-case gamedir -> package title
	var total int64
	counted := map[string]bool{}
	for _, id := range pkgIDs {
		pl, err := resolveQuake(ctx, d, bases, id)
		if errors.Is(err, errOtherFamily) {
			continue
		}
		quakeIDs = append(quakeIDs, id)
		if err != nil {
			warn("%v", err)
			continue
		}
		g := strings.ToLower(pl.manifest.Quake.Gamedir)
		if other, clash := gamedirOwner[g]; clash {
			warn("%s: gamedir %s is already used by %s, skipped", pl.pkg.Title, pl.manifest.Quake.Gamedir, other)
			continue
		}
		gamedirOwner[g] = pl.pkg.Title
		plans[id] = pl
		for _, e := range pl.manifest.LoadOrder {
			if !counted[e.FileID] {
				counted[e.FileID] = true
				total += e.Size
			}
		}
	}
	if d.Total != nil {
		d.Total(total)
	}

	// Phase 2: download and install.
	newPkgs := map[string]state.QuakePackage{}
	for _, id := range quakeIDs {
		prior, hadPrior := d.State.Quake[id]
		pl := plans[id]
		if pl == nil {
			if hadPrior {
				newPkgs[id] = prior // transient failure: keep what worked before
			}
			res.Skipped++
			continue
		}
		d.logf("Syncing %s", pl.pkg.Title)
		qp, err := installQuake(ctx, d, basedir, pl)
		if err != nil {
			warn("%s: %v", pl.pkg.Title, err)
			if hadPrior {
				newPkgs[id] = prior
			}
			res.Skipped++
			continue
		}
		if hadPrior && (prior.BaseDir != qp.BaseDir || prior.Gamedir != qp.Gamedir) {
			removeQuakeInstall(d, id, prior, warn)
		}
		newPkgs[id] = qp
		res.Synced++
		d.logf("%s: installed %d file(s) into %s", pl.pkg.Title, len(qp.Files), filepath.Join(basedir, qp.Gamedir))
		if ctx.Err() != nil {
			break
		}
	}
	if ctx.Err() != nil {
		for id, p := range d.State.Quake {
			if _, ok := newPkgs[id]; !ok {
				newPkgs[id] = p
			}
		}
		d.State.Quake = newPkgs
		d.State.Save()
		return res, ctx.Err()
	}

	// Phase 3: packages no longer selected.
	var gone []string
	for id := range d.State.Quake {
		if _, ok := newPkgs[id]; !ok {
			gone = append(gone, id)
		}
	}
	sort.Strings(gone)
	for _, id := range gone {
		p := d.State.Quake[id]
		if !d.DeleteFiles {
			newPkgs[id] = p // still on disk: remembered so a later sync can remove it
			d.logf("%s is no longer selected; its gamedir %s stays (tick \"also delete\" to remove it)", p.Title, p.Gamedir)
			continue
		}
		removeQuakeInstall(d, id, p, warn)
	}
	if d.DeleteFiles {
		used := map[string]bool{}
		for _, p := range newPkgs {
			for _, dir := range p.Dirs {
				used[dir] = true
			}
		}
		for _, p := range d.State.Packages {
			for _, dir := range p.Dirs {
				used[dir] = true
			}
		}
		for _, p := range d.State.Quake {
			for _, dir := range p.Dirs {
				if !used[dir] && strings.HasPrefix(dir, d.Cfg.LibraryDir+string(filepath.Separator)) {
					used[dir] = true
					removeDir(dir)
					d.logf("Removed %s", dir)
				}
			}
		}
	}

	d.State.QuakeSelected = selected
	d.State.Quake = newPkgs
	if err := d.State.Save(); err != nil {
		return res, fmt.Errorf("saving state: %w", err)
	}
	return res, nil
}

func removeQuakeInstall(d Deps, id string, p state.QuakePackage, warn func(string, ...any)) {
	if p.BaseDir == "" || p.Gamedir == "" {
		return
	}
	kept, err := quakeinstall.Remove(p.BaseDir, p.Gamedir, id)
	switch {
	case err != nil:
		warn("%s: not removed: %v", p.Title, err)
	case len(kept) > 0:
		d.logf("Removed %s from %s; kept %d file(s) the game wrote there (saves, config)", p.Title, filepath.Join(p.BaseDir, p.Gamedir), len(kept))
	default:
		d.logf("Removed %s", filepath.Join(p.BaseDir, p.Gamedir))
	}
}

func resolveQuake(ctx context.Context, d Deps, bases *quake.BaseGames, packageID string) (*quakePlan, error) {
	pkg, err := d.Client.Package(ctx, packageID)
	if err != nil {
		return nil, fmt.Errorf("package %s: %w", packageID, err)
	}
	if dwm.GameFamily(pkg.Family) != dwm.FamilyQuake {
		return nil, errOtherFamily
	}
	releaseID, err := latestRelease(d, pkg)
	if err != nil {
		return nil, err
	}
	m, err := d.Client.Manifest(ctx, releaseID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pkg.Title, err)
	}
	if dwm.GameFamily(m.Family) != dwm.FamilyQuake || m.Quake == nil {
		return nil, fmt.Errorf("%s: the server sent no Quake details for release %s, skipped", pkg.Title, releaseID)
	}
	if len(m.LoadOrder) == 0 {
		return nil, fmt.Errorf("%s: release has no files, skipped", pkg.Title)
	}
	pl := &quakePlan{pkg: pkg, manifest: m}
	id, title, trusted := "quake", "Quake", []string(nil)
	if m.Iwad != nil {
		id, title, trusted = m.Iwad.GameID, m.Iwad.Title, m.Iwad.TrustedSha256
	}
	pl.base, err = bases.Find(id, title, trusted)
	if err != nil {
		return nil, fmt.Errorf("%s %v", pkg.Title, err)
	}
	if err := quakeinstall.ValidGamedir(m.Quake.Gamedir, pl.base.Folder); err != nil {
		return nil, fmt.Errorf("%s: %v", pkg.Title, err)
	}
	return pl, nil
}

func installQuake(ctx context.Context, d Deps, basedir string, pl *quakePlan) (state.QuakePackage, error) {
	m := pl.manifest
	var srcs []quakeinstall.Source
	var dirs []string
	seen := map[string]bool{}
	for _, e := range m.LoadOrder {
		dir := filepath.Join(d.Cfg.LibraryDir, "releases", fsutil.SafeName(e.ReleaseID))
		p, err := fetch.Ensure(ctx, d.Client, fetch.File{FileID: e.FileID, Name: e.Name, Size: e.Size, Sha256: e.Sha256}, dir, d.Progress)
		if err != nil {
			return state.QuakePackage{}, err
		}
		root := ""
		if e.ArchiveRoot != nil {
			root = *e.ArchiveRoot
		}
		srcs = append(srcs, quakeinstall.Source{Zip: p, Name: e.Name, Root: root, InstallDir: e.InstallDir})
		if !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	files, err := quakeinstall.Install(basedir, m.Quake.Gamedir, srcs, quakeinstall.Options{
		PackageID: pl.pkg.PackageID, ReleaseID: m.RootReleaseID, Reserved: []string{pl.base.Folder},
	})
	if err != nil {
		return state.QuakePackage{}, err
	}
	return state.QuakePackage{
		Title: pl.pkg.Title, ReleaseID: m.RootReleaseID, BaseDir: basedir, Gamedir: m.Quake.Gamedir,
		BaseGame: pl.base.ID, StartMap: m.Quake.StartMap, Files: files, Dirs: dirs,
	}, nil
}
