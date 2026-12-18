package ctl

import (
	"reflect"
	"testing"

	"fps-bridge/internal/bmm"
	"fps-bridge/internal/config"
)

func TestLibraryAndPlanGames(t *testing.T) {
	cols := []bmm.Collection{
		{CollectionID: "mixed", Name: "Mixed", PackageIDs: []string{"d1", "q1", "q2a", "draft", "unreal"}},
		{CollectionID: "duke", Name: "Duke", PackageIDs: []string{"b1", "b2"}},
		{CollectionID: "hl", Name: "HL", PackageIDs: []string{"h1"}},
		{CollectionID: "empty", Name: "Empty"},
	}
	released := map[string]string{"d1": "doom", "q1": "quake", "q2a": "quake2", "unreal": "", "b1": "build", "b2": "build", "h1": "halflife"}
	shown := []string{"doom", "quake", "quake2", "build"} // Half-Life hidden
	lib := libraryCollections(cols, released, shown)
	if len(lib) != 3 || lib[0].CollectionID != "mixed" || lib[1].CollectionID != "duke" || lib[2].CollectionID != "empty" {
		t.Fatalf("library = %+v", lib)
	}
	if got := lib[0].GameList(); !reflect.DeepEqual(got, []string{"doom", "quake", "quake2"}) || len(lib[0].PackageIDs) != 3 {
		t.Fatalf("mixed games = %v, packages %v", got, lib[0].PackageIDs)
	}

	prev := map[string][]string{"quake": {"old"}}
	plans := planGames([]string{"mixed"}, lib, func(g string) []string { return prev[g] }, shown, "")
	want := []gamePlan{{"doom", []string{"mixed"}}, {"quake", []string{"mixed"}}, {"quake2", []string{"mixed"}}}
	if !reflect.DeepEqual(plans, want) {
		t.Fatalf("plans = %+v", plans)
	}
	// Unticking everything still runs games that had a choice, to remove their packages.
	plans = planGames(nil, lib, func(g string) []string { return prev[g] }, shown, "")
	if !reflect.DeepEqual(plans, []gamePlan{{"quake", []string{}}}) {
		t.Fatalf("plans without selection = %+v", plans)
	}
	// The filter limits the sync to one game.
	plans = planGames([]string{"mixed", "duke"}, lib, func(string) []string { return nil }, shown, config.GameBuild)
	if !reflect.DeepEqual(plans, []gamePlan{{"build", []string{"duke"}}}) {
		t.Fatalf("build plans = %+v", plans)
	}
}

func TestShownGames(t *testing.T) {
	c := config.Config{HiddenGames: []string{"halflife"}}
	if got := c.ShownGames(); !reflect.DeepEqual(got, []string{"doom", "quake", "quake2", "build"}) || c.Shown("halflife") {
		t.Fatalf("shown = %v", got)
	}
}
