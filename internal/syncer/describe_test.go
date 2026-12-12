package syncer

import (
	"strings"
	"testing"

	"doom-bridge/internal/dwm"
)

func TestDescribeAddsFacts(t *testing.T) {
	p := &dwm.Package{Title: "T", Authors: []string{"A", "B"}, Summary: "32 maps", Description: "Long text",
		Categories: []string{"c1"}, Tags: []string{"t1", "gone"}, Games: []string{"doom2"}}
	tax := &dwm.Taxonomy{Categories: []dwm.Named{{ID: "c1", Name: "Megawad"}},
		Tags: []dwm.Named{{ID: "t1", Name: "Slaughter"}}, Games: []dwm.Named{{ID: "doom2", Name: "Doom II"}}}
	e := describe(p, &dwm.Release{Version: "1.2", Notes: "fixed"}, tax)
	for _, want := range []string{"Category: Megawad", "Tags: Slaughter", "For: Doom II", "Version: 1.2", "32 maps", "Long text", "Release notes: fixed"} {
		if !strings.Contains(e.Description, want) {
			t.Errorf("missing %q in %q", want, e.Description)
		}
	}
	if e.Author != "A, B" || strings.Contains(e.Description, "gone") {
		t.Errorf("bad entry %+v", e)
	}
	plain := describe(&dwm.Package{Title: "X", Summary: "s"}, nil, &dwm.Taxonomy{})
	if plain.Description != "s" {
		t.Errorf("plain = %q", plain.Description)
	}
}
