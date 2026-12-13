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

func TestStandalonePathAndPorts(t *testing.T) {
	c := Config{LibraryDir: "/lib"}
	if c.StandalonePath() != filepath.Join("/lib", "launchers", "doom-bridge.json") {
		t.Fatal(c.StandalonePath())
	}
	c.Ports = []Port{{Name: "UZDoom"}}
	if c.PortByName("uzdoom") == nil || c.PortByName("nope") != nil {
		t.Fatal("PortByName")
	}
}
