package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		tag, cur string
		want     bool
	}{
		{"v1.0.1", "v1.0.0", true}, {"v1.10.0", "v1.9.9", true}, {"v1.0.0", "v1.0.0", false},
		{"v0.9.0", "v1.0.0", false}, {"v2.0.0", "dev", false}, {"junk", "v1.0.0", false},
	}
	for _, c := range cases {
		if got := newer(c.tag, c.cur); got != c.want {
			t.Errorf("newer(%q,%q)=%v", c.tag, c.cur, got)
		}
	}
}

func TestCheckAndApply(t *testing.T) {
	payload := []byte("new binary")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dl" {
			w.Write(payload)
			return
		}
		fmt.Fprintf(w, `{"tag_name":"v1.2.0","assets":[{"name":%q,"browser_download_url":%q,"size":%d,"digest":"sha256:%s"}]}`,
			AssetName, srv.URL+"/dl", len(payload), digest)
	}))
	defer srv.Close()

	if rel, err := check(context.Background(), srv.Client(), srv.URL, "v1.2.0"); err != nil || rel != nil {
		t.Fatalf("same version: %v %v", rel, err)
	}
	if rel, err := check(context.Background(), srv.Client(), srv.URL, "dev"); err != nil || rel != nil {
		t.Fatalf("dev build: %v %v", rel, err)
	}
	rel, err := check(context.Background(), srv.Client(), srv.URL, "v1.1.0")
	if err != nil || rel == nil || rel.Tag != "v1.2.0" {
		t.Fatalf("check: %v %v", rel, err)
	}
	exe := filepath.Join(t.TempDir(), "doom-bridge")
	os.WriteFile(exe, []byte("old"), 0o755)
	if err := apply(context.Background(), srv.Client(), rel, exe, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(payload) {
		t.Fatalf("exe = %q", b)
	}
	// Corrupt download must leave the old binary alone.
	rel.SHA256 = "00" + rel.SHA256[2:]
	os.WriteFile(exe, []byte("old"), 0o755)
	if err := apply(context.Background(), srv.Client(), rel, exe, nil); err == nil {
		t.Fatal("expected checksum error")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatalf("exe replaced despite bad checksum: %q", b)
	}
	if m, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".doom-bridge-update-*")); len(m) != 0 {
		t.Fatalf("temp files left: %v", m)
	}
}

func TestAppImageCopyUpdatesFromTheAppImageAsset(t *testing.T) {
	img := filepath.Join(t.TempDir(), "Doom-Bridge.AppImage")
	os.WriteFile(img, []byte("old"), 0o755)
	t.Setenv("APPIMAGE", img)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"tag_name":"v2.0.0","assets":[`+
			`{"name":%q,"browser_download_url":%q,"size":1,"digest":"sha256:%064d"},`+
			`{"name":%q,"browser_download_url":%q,"size":2,"digest":"sha256:%064d"}]}`,
			AssetName, srv.URL+"/bin", 1, AppImageAssetName, srv.URL+"/img", 2)
	}))
	defer srv.Close()
	rel, err := check(context.Background(), srv.Client(), srv.URL, "v1.0.0")
	if err != nil || rel == nil || !strings.HasSuffix(rel.URL, "/img") {
		t.Fatalf("got %+v %v", rel, err)
	}
	if p, err := target(); err != nil || p != img {
		t.Fatalf("target = %q %v", p, err)
	}
}
