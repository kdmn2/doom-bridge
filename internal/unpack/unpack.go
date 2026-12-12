// Package unpack extracts game files from a zip that only wraps them, such as the zips
// found on idgames. A real resource archive (a zip with no WAD/PK3 members) is left alone,
// because engines load those directly.
package unpack

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"doom-bridge/internal/fsutil"
)

const maxMember = 4 << 30 // 4 GiB per extracted file

func isGame(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".wad", ".pk3", ".pk7", ".ipk3", ".ipk7":
		return true
	}
	return false
}

func isPatch(name string) bool {
	e := strings.ToLower(path.Ext(name))
	return e == ".deh" || e == ".bex"
}

func stem(name string) string {
	b := strings.ToLower(path.Base(name))
	return strings.TrimSuffix(b, path.Ext(b))
}

// Wrapped reports whether the zip at zipPath wraps game files, and if so extracts the
// ones to load into destDir and returns their paths in load order. The main file is the
// largest WAD/PK3 member; DEH/BEX members named like it are loaded after it. Other
// members (readmes, optional add-on WADs) are not extracted; their names are in skipped.
func Wrapped(zipPath, destDir string) (loads []string, skipped []string, wrapped bool, err error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, nil, false, nil // not a readable zip: let the engine decide
	}
	defer zr.Close()

	var main *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") || !isGame(f.Name) {
			continue
		}
		if main == nil || f.UncompressedSize64 > main.UncompressedSize64 {
			main = f
		}
	}
	if main == nil {
		return nil, nil, false, nil
	}
	want := []*zip.File{main}
	for _, f := range zr.File {
		switch {
		case f == main || f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/"):
		case isPatch(f.Name) && stem(f.Name) == stem(main.Name):
			want = append(want, f)
		case isGame(f.Name):
			skipped = append(skipped, path.Base(f.Name))
		}
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, nil, true, err
	}
	seen := map[string]bool{}
	for _, f := range want {
		name := fsutil.SafeName(path.Base(f.Name))
		if seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		dest := filepath.Join(destDir, name)
		if err := extract(f, dest); err != nil {
			return nil, nil, true, fmt.Errorf("%s: %w", f.Name, err)
		}
		loads = append(loads, dest)
	}
	return loads, skipped, true, nil
}

func extract(f *zip.File, dest string) error {
	if f.UncompressedSize64 > maxMember {
		return fmt.Errorf("member too large (%d bytes)", f.UncompressedSize64)
	}
	if st, err := os.Stat(dest); err == nil && uint64(st.Size()) == f.UncompressedSize64 {
		return nil // already extracted; the zip's CRC was verified when it was written
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	part := dest + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(rc, int64(f.UncompressedSize64)+1)) // reads to EOF so the CRC is checked
	cerr := out.Close()
	if err == nil {
		err = cerr
	}
	if err == nil && uint64(n) != f.UncompressedSize64 {
		err = fmt.Errorf("extracted %d bytes, expected %d", n, f.UncompressedSize64)
	}
	if err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, dest)
}
