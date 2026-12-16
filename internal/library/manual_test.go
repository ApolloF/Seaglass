package library

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func manualFound() Found {
	return Found{Title: "Figure Portal", SortTitle: "figure portal", Exe: `D:\Tools\Portal\start.cmd`, Args: "-boot"}
}

// A game added by hand keeps everything through rescans and store syncs:
// it's never seen by a scan, so it would otherwise be marked uninstalled.
func TestManualGameSurvivesScansAndOwnedSync(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	g, err := s.AddManual(manualFound(), "-quit", now)
	if err != nil {
		t.Fatal(err)
	}
	if g.Key != `manual:d:\tools\portal\start.cmd` || g.Source != Manual || g.SourceLabel != ManualLabel || !g.Installed || !g.UserExe {
		t.Fatalf("added = %+v", g)
	}
	if g.Dir != `D:\Tools\Portal` || g.WorkDir != g.Dir || g.QuitArgs != "-quit" || g.Args != "-boot" {
		t.Fatalf("launch = %+v", g)
	}
	// It becomes a Steam game for its metadata: the account owning that app
	// mustn't mark it or fold an owned-only game into it.
	if _, err := s.Update(g.ID, func(x *Game) { x.SteamAppID = 620 }); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Get(g.ID)
	found := []Found{{Key: `c:\games\halo`, Title: "Halo", Dir: `C:\Games\Halo`, Source: "folder"}}
	s.ApplyScan(found, now.Add(time.Hour))
	s.ApplyScan(found, now.Add(2*time.Hour))
	s.ApplyOwned("steam", []Owned{{Store: "steam", ID: "620", Title: "Portal 2", InstallURI: "steam://install/620"}}, now.Add(3*time.Hour))
	s.ApplyScan(found, now.Add(4*time.Hour)) // folds owned-only games into found ones
	after, ok := s.Get(g.ID)
	if !ok || !reflect.DeepEqual(before, after) {
		t.Errorf("changed:\n%+v\n%+v", before, after)
	}
	if len(s.Games()) != 3 { // the manual game, Halo, and Portal 2 owned-only
		t.Errorf("%d games", len(s.Games()))
	}
}

func TestAddManualRefusesDuplicates(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	s.ApplyScan([]Found{{Key: `c:\games\hades`, Title: "Hades", Dir: `C:\Games\Hades`, Exe: `C:\Games\Hades\Hades.exe`, Source: "folder"}}, now)
	first, err := s.AddManual(manualFound(), "", now)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		f    Found
		want string
	}{
		{"same program", Found{Title: "Again", Exe: `d:\tools\portal\START.cmd`}, "already in the library as"},
		{"a found game's folder", Found{Title: "Hades mod", Exe: `C:\Games\Hades\mod.cmd`}, "use game launch"},
		{"a found game's folder, given", Found{Title: "Hades mod", Exe: `D:\Mods\run.cmd`, Dir: `c:\games\hades\`}, "use game launch"},
		{"no program", Found{Title: "Nothing"}, "needs a name and a program"},
	} {
		if _, err := s.AddManual(tc.f, "", now); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// Another game added by hand in the same folder is fine: only scans
	// own a folder.
	if _, err := s.AddManual(Found{Title: "Portal tool", Exe: `D:\Tools\Portal\tool.exe`}, "", now); err != nil {
		t.Errorf("second program in the folder: %v", err)
	}
	// Changing the program changes the key, but not onto another game's.
	if err := s.SetManualProgram(first.ID, `D:\Tools\Portal\tool.exe`); err == nil {
		t.Error("took another game's program")
	}
	if err := s.SetManualProgram(first.ID, `D:\Tools\Portal\boot.cmd`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(first.ID, func(g *Game) { g.Exe = `D:\Tools\Portal\boot.cmd` }); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.Get(first.ID); g.Key != `manual:d:\tools\portal\boot.cmd` {
		t.Errorf("key = %s", g.Key)
	}
	if _, err := s.AddManual(manualFound(), "", now); err != nil {
		t.Errorf("the old program is free again: %v", err)
	}
}

func TestRemoveManualOnly(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	s.ApplyScan([]Found{{Key: `c:\games\hades`, Title: "Hades", Dir: `C:\Games\Hades`, Source: "folder"}}, now)
	scanned := s.Games()[0]
	if _, err := s.RemoveManual(scanned.ID); !errors.Is(err, ErrNotManual) {
		t.Errorf("removed a scanned game: %v", err)
	}
	g, _ := s.AddManual(manualFound(), "", now)
	if _, err := s.RemoveManual(g.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get(g.ID); ok {
		t.Error("still there")
	}
	if _, err := s.RemoveManual(g.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("twice: %v", err)
	}
}

func TestWithUserShowsOverMeta(t *testing.T) {
	g := Game{Meta: &Meta{Description: "store", Developers: []string{"A"}, Genres: []string{"RPG"}, ReleaseDate: "Feb 25, 2022", ReleaseYear: 2022, Cover: "/art/x.jpg"}}
	if got := g.WithUser(); got.Meta != g.Meta {
		t.Error("no user fields should leave the game as is")
	}
	g.User = &UserMeta{Description: "mine", Publishers: []string{"P"}, ReleaseDate: "2019-03-01"}
	got := g.WithUser()
	m := got.Meta
	if m.Description != "mine" || m.Developers[0] != "A" || m.Publishers[0] != "P" || m.Genres[0] != "RPG" || m.ReleaseDate != "2019-03-01" || m.ReleaseYear != 2019 || m.Cover != "/art/x.jpg" {
		t.Errorf("merged = %+v", m)
	}
	if g.Meta.Description != "store" {
		t.Error("the stored metadata changed")
	}
	// Without store metadata the user's still shows.
	if got := (Game{User: &UserMeta{Genres: []string{"Puzzle"}}}).WithUser(); got.Meta == nil || got.Meta.Genres[0] != "Puzzle" {
		t.Errorf("no meta: %+v", got.Meta)
	}
}

// Libraries saved before games could be added by hand or given their own
// details load as they were.
func TestOldLibraryLoadsUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.json")
	old := `{"version":2,"nextId":3,"games":[{"id":1,"key":"c:\\games\\hades","title":"Hades","sortTitle":"hades","source":"folder","sourceLabel":"Folder","external":false,"installed":true,"dir":"C:\\Games\\Hades","how":"","matchHow":"","confidence":90,"needsReview":false,"addedAt":1,"seenAt":1,"playtime":60,"meta":{"description":"d"}}]}`
	if err := writeAtomic(path, []byte(old)); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	g, ok := s.Get(1)
	if !ok || g.User != nil || g.Meta.Description != "d" || g.Playtime != 60 || g.IsManual() {
		t.Errorf("loaded = %+v", g)
	}
}
