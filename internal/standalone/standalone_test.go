package standalone

import (
	"os"
	"path/filepath"
	"testing"

	"doom-bridge/internal/config"
	"doom-bridge/internal/runner"
)

func exe(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	os.WriteFile(p, []byte("x"), 0o755)
	return p
}

func TestOpenCreatesOwnFile(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{Standalone: true, LibraryDir: filepath.Join(dir, "lib")}
	if _, err := Open(cfg); err == nil {
		t.Fatal("expected an error without ports")
	}
	cfg.Ports = []config.Port{{Name: "uzdoom", Path: exe(t, dir, "uzdoom"), Family: "ZDoom"}, {Name: "gone", Path: filepath.Join(dir, "nope")}}
	if _, err := Open(cfg); err == nil {
		t.Fatal("expected an error without an IWAD folder")
	}
	cfg.IWADDir = filepath.Join(dir, "iwads")
	doc, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	engs := doc.Engines()
	if len(engs) != 1 || engs[0].Name != "uzdoom" || engs[0].ID != runner.EngineID("uzdoom") || engs[0].Family != "ZDoom" {
		t.Fatalf("engines = %+v", engs)
	}
	if doc.IWADDir() != cfg.IWADDir || !doc.UsesAbsolutePaths() {
		t.Fatal("iwad dir / absolute paths")
	}
}

func TestImportAndScan(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{LibraryDir: filepath.Join(dir, "lib"), OptionsPath: "../runner/testdata/options.json"}
	got, err := Import(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Ports) != 5 || got.PortByName("uzdoom") == nil || got.PortByName("uzdoom").Family != "ZDoom" {
		t.Fatalf("ports = %+v", got.Ports)
	}
	if got.IWADDir != "/home/deck/Documents/doom/iwad" {
		t.Fatalf("iwad dir = %q", got.IWADDir)
	}
	if _, err := os.Stat(got.StandalonePath()); err != nil {
		t.Fatalf("own file not written: %v", err)
	}
	// Importing again keeps the user's settings on a port.
	got.Ports[0].Args = "-x"
	again, err := Import(got)
	if err != nil || again.Ports[0].Args != "-x" || len(again.Ports) != 5 {
		t.Fatalf("second import: %v %+v", err, again.Ports)
	}
}

func TestAddPort(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{}
	cfg, err := AddPort(cfg, exe(t, dir, "gzdoom"))
	if err != nil || len(cfg.Ports) != 1 || cfg.Ports[0].Name != "gzdoom" || cfg.Ports[0].Family != "ZDoom" {
		t.Fatalf("%v %+v", err, cfg.Ports)
	}
	if _, err := AddPort(cfg, exe(t, dir, "gzdoom")); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err := AddPort(cfg, filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing program accepted")
	}
	odd, _ := AddPort(config.Config{}, exe(t, dir, "mystery"))
	if odd.Ports[0].Family != "PrBoom" {
		t.Fatalf("unknown family = %q", odd.Ports[0].Family)
	}
}
