package config

import (
	"path/filepath"
	"testing"
)

func TestParseEnv(t *testing.T) {
	m := ParseEnv("A=1 B=two  junk =x C=")
	if len(m) != 3 || m["A"] != "1" || m["B"] != "two" || m["C"] != "" {
		t.Fatalf("%v", m)
	}
}

func TestEffectivePath(t *testing.T) {
	c := Config{OptionsPath: "/x/options.json", LibraryDir: "/lib"}
	if c.EffectiveOptionsPath() != "/x/options.json" {
		t.Fatal("legacy path")
	}
	c.Standalone = true
	if c.EffectiveOptionsPath() != filepath.Join("/lib", "launchers", "doom-bridge.json") {
		t.Fatal(c.EffectiveOptionsPath())
	}
	c.Ports = []Port{{Name: "UZDoom"}}
	if c.PortByName("uzdoom") == nil || c.PortByName("nope") != nil {
		t.Fatal("PortByName")
	}
}
