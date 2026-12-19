package ctl

import (
	"strings"
	"testing"

	"fps-bridge/internal/bmm"
	"fps-bridge/internal/config"
)

func TestFilterCollections(t *testing.T) {
	cols := []bmm.Collection{
		{CollectionID: "doom", PackageIDs: []string{"d1", "d2", "unreleased"}},
		{CollectionID: "quake", PackageIDs: []string{"q1"}},
		{CollectionID: "mixed", PackageIDs: []string{"d1", "q1", "q2"}},
		{CollectionID: "empty"},
	}
	released := map[string]string{"d1": "doom", "d2": "doom", "q1": "quake", "q2": "quake"}
	show := func(game string) string {
		var out []string
		for _, c := range filterCollections(cols, released, game) {
			out = append(out, c.CollectionID+":"+strings.Join(c.PackageIDs, "+"))
		}
		return strings.Join(out, " ")
	}
	if got := show(config.GameDoom); got != "doom:d1+d2 mixed:d1 empty:" {
		t.Fatal(got)
	}
	if got := show(config.GameQuake); got != "quake:q1 mixed:q1+q2" {
		t.Fatal(got)
	}
	if len(cols[2].PackageIDs) != 3 {
		t.Fatal("input changed")
	}
}

func TestCollectionsWithServerFamily(t *testing.T) {
	cols := []bmm.Collection{
		{CollectionID: "qfav", Family: "quake", PackageIDs: []string{"q1", "d1"}}, // d1 is a stray
		{CollectionID: "qempty", Family: "quake"},
		{CollectionID: "dfav", Family: "doom", PackageIDs: []string{"d1"}},
	}
	released := map[string]string{"d1": "doom", "q1": "quake"}
	show := func(game string) string {
		var out []string
		for _, c := range filterCollections(cols, released, game) {
			out = append(out, c.CollectionID+":"+strings.Join(c.PackageIDs, "+"))
		}
		return strings.Join(out, " ")
	}
	if got := show(config.GameDoom); got != "dfav:d1" {
		t.Fatal(got)
	}
	if got := show(config.GameQuake); got != "qfav:q1 qempty:" {
		t.Fatal(got)
	}
	var lib []string
	for _, c := range libraryCollections(cols, released, []string{config.GameDoom, config.GameQuake}) {
		lib = append(lib, c.CollectionID+":"+strings.Join(c.PackageIDs, "+"))
	}
	if got := strings.Join(lib, " "); got != "qfav:q1 qempty: dfav:d1" {
		t.Fatal(got)
	}
	lib = nil
	for _, c := range libraryCollections(cols, released, []string{config.GameDoom}) {
		lib = append(lib, c.CollectionID)
	}
	if got := strings.Join(lib, " "); got != "dfav" {
		t.Fatal("doom only:", got)
	}
}
