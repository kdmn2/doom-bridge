// Package fetch downloads release files with resume and SHA-256 verification.
package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"doom-bridge/internal/dwm"
	"doom-bridge/internal/fsutil"
)

// Source opens file bytes; *dwm.Client satisfies it.
type Source interface {
	OpenFile(ctx context.Context, fileID string, offset int64) (io.ReadCloser, bool, error)
}

var _ Source = (*dwm.Client)(nil)

// File describes what must end up on disk.
type File struct {
	FileID string
	Name   string
	Size   int64
	Sha256 string
}

// Ensure makes sure dir/<name> exists with the expected size and hash and returns its path.
// A matching existing file is reused; a partial download is resumed; a bad one is replaced.
// progress receives the number of newly downloaded bytes.
func Ensure(ctx context.Context, src Source, f File, dir string, progress func(int64)) (string, error) {
	if f.FileID == "" || len(f.Sha256) != 64 {
		return "", fmt.Errorf("%s: incomplete file description from server", f.Name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, fsutil.SafeName(f.Name))
	if ok, _ := matches(dest, f); ok {
		return dest, nil
	}
	part := dest + ".part"
	var offset int64
	if st, err := os.Stat(part); err == nil {
		if st.Size() < f.Size {
			offset = st.Size()
		} else {
			os.Remove(part)
		}
	}
	body, ranged, err := src.OpenFile(ctx, f.FileID, offset)
	if err != nil {
		return "", fmt.Errorf("%s: %w", f.Name, err)
	}
	defer body.Close()
	flags := os.O_CREATE | os.O_WRONLY
	if ranged && offset > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
		offset = 0
	}
	out, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(out, &countReader{r: io.LimitReader(body, f.Size-offset+1), fn: progress})
	cerr := out.Close()
	if err != nil {
		return "", fmt.Errorf("%s: download interrupted: %w", f.Name, err) // .part kept for resume
	}
	if cerr != nil {
		return "", cerr
	}
	if offset+n != f.Size {
		return "", fmt.Errorf("%s: got %d bytes, expected %d", f.Name, offset+n, f.Size)
	}
	if ok, got := matches(part, f); !ok {
		os.Remove(part)
		return "", fmt.Errorf("%s: SHA-256 mismatch (got %s)", f.Name, got)
	}
	if err := os.Rename(part, dest); err != nil {
		return "", err
	}
	return dest, nil
}

type countReader struct {
	r  io.Reader
	fn func(int64)
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 && c.fn != nil {
		c.fn(int64(n))
	}
	return n, err
}

func matches(path string, f File) (bool, string) {
	st, err := os.Stat(path)
	if err != nil || st.Size() != f.Size {
		return false, ""
	}
	sum, err := HashFile(path)
	if err != nil {
		return false, ""
	}
	return strings.EqualFold(sum, f.Sha256), sum
}

// HashFile returns the lower-case hex SHA-256 of a file.
func HashFile(path string) (string, error) {
	fh, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.Copy(h, fh); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
