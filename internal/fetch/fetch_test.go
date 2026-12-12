package fetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type src struct {
	data        []byte
	lastOffset  int64
	ignoreRange bool
}

func (s *src) OpenFile(_ context.Context, _ string, off int64) (io.ReadCloser, bool, error) {
	s.lastOffset = off
	if off > 0 && !s.ignoreRange {
		return io.NopCloser(strings.NewReader(string(s.data[off:]))), true, nil
	}
	return io.NopCloser(strings.NewReader(string(s.data))), false, nil
}

func file(b []byte) File {
	h := sha256.Sum256(b)
	return File{FileID: "f", Name: "a.wad", Size: int64(len(b)), Sha256: hex.EncodeToString(h[:])}
}

func TestResume(t *testing.T) {
	data := []byte("0123456789abcdef")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.wad.part"), data[:6], 0o644)
	s := &src{data: data}
	p, err := Ensure(context.Background(), s, file(data), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.lastOffset != 6 {
		t.Fatalf("offset %d", s.lastOffset)
	}
	if b, _ := os.ReadFile(p); string(b) != string(data) {
		t.Fatalf("got %q", b)
	}
}

func TestResumeServerIgnoresRange(t *testing.T) {
	data := []byte("0123456789abcdef")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.wad.part"), data[:6], 0o644)
	p, err := Ensure(context.Background(), &src{data: data, ignoreRange: true}, file(data), dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != string(data) {
		t.Fatalf("got %q", b)
	}
}

func TestHashMismatchLeavesNothing(t *testing.T) {
	data := []byte("0123456789")
	f := file(data)
	f.Sha256 = strings.Repeat("0", 64)
	dir := t.TempDir()
	if _, err := Ensure(context.Background(), &src{data: data}, f, dir, nil); err == nil {
		t.Fatal("expected mismatch")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestOversizedBodyRejected(t *testing.T) {
	data := []byte("0123456789")
	f := file(data[:5])
	if _, err := Ensure(context.Background(), &src{data: data}, f, t.TempDir(), nil); err == nil {
		t.Fatal("expected size error")
	}
}

func TestNameCannotEscapeDir(t *testing.T) {
	data := []byte("x")
	f := file(data)
	f.Name = "../../evil.wad"
	dir := t.TempDir()
	p, err := Ensure(context.Background(), &src{data: data}, f, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(p) != dir {
		t.Fatalf("escaped: %s", p)
	}
}
