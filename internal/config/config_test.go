package config

import (
	"os"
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

func TestSaveDir(t *testing.T) {
	home, _ := os.UserHomeDir()
	c := Config{LibraryDir: "/lib"}
	for tmpl, want := range map[string]string{
		"":                           "/lib/saves/p1/uz",
		"/data/saves":                "/data/saves/p1/uz",
		"~/g/saves/<package>/<port>": home + "/g/saves/p1/uz",
		"/s/<port>/<package>":        "/s/uz/p1",
		"/s/<package>":               "/s/p1",
	} {
		c.SavesDir = tmpl
		if got := c.SaveDir("p1", "uz"); got != want {
			t.Errorf("%q: got %s, want %s", tmpl, got, want)
		}
	}
	c.SavesDir = "/s/<package>/<port>"
	if got := c.SaveDir("p1", ""); got != "/s/p1/default" {
		t.Errorf("no port: %s", got)
	}
}
