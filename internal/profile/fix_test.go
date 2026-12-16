package profile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func flush(t *testing.T, ss ...*Store) {
	t.Helper()
	for _, s := range ss {
		if err := s.Flush(); err != nil {
			t.Fatal(err)
		}
	}
}

func total(s *Store, keys []string) int64 {
	pt, _ := s.Merged().Game(keys)
	return pt
}

// A game's total counts every key it was played under, on every PC, plus
// every PC's corrections; corrections go to this PC's file under the
// game's first key and travel to the other PCs with it.
func TestCorrectionsAcrossPCsAndKeys(t *testing.T) {
	dir := t.TempDir()
	desk, tv := open(t, dir, "desk"), open(t, dir, "tv")
	for _, s := range []*Store{desk, tv} {
		if _, err := s.SetOwner("anna"); err != nil {
			t.Fatal(err)
		}
	}
	keys := []string{"steam:10", "title:game"}
	desk.AddPlaytime("steam:10", "Game", 600)
	desk.AddPlaytime("title:game", "Game", 300) // before it was matched to Steam
	tv.AddPlaytime("steam:10", "Game", 900)
	flush(t, desk, tv)
	if got := total(desk, keys); got != 1800 {
		t.Fatalf("total before = %d", got)
	}

	// Set: the total becomes exactly what was asked, on both PCs.
	f, err := desk.SetTotal(keys, "Game", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if f.Old != 1800 || f.New != 1000 {
		t.Errorf("fix = %+v", f)
	}
	flush(t, desk)
	for _, s := range []*Store{desk, tv} {
		if got := total(s, keys); got != 1000 {
			t.Errorf("%s: total after set = %d", s.pc, got)
		}
	}
	if g := desk.mine.Games["steam:10"]; g.Adjust != -800 || g.Playtime != 600 || len(g.Fixes) != 1 {
		t.Errorf("desk's file: %+v", g)
	}

	// More play adds on top of the correction.
	tv.AddPlaytime("steam:10", "Game", 60)
	flush(t, tv)
	if got := total(desk, keys); got != 1060 {
		t.Errorf("after more play = %d", got)
	}

	// Add, then undo it and the set: back to everything played.
	if _, err := tv.AddTotal(keys, "Game", 3600); err != nil {
		t.Fatal(err)
	}
	flush(t, tv)
	if got := total(desk, keys); got != 4660 {
		t.Errorf("after add = %d", got)
	}
	// The desk can't undo the TV's correction, only its own.
	if f, err := desk.UndoFix(keys); err != nil || f.New != 1000 {
		t.Fatalf("undo on desk: %+v %v", f, err)
	}
	if _, err := desk.UndoFix(keys); !errors.Is(err, ErrNoFix) {
		t.Errorf("second undo on desk: %v", err)
	}
	if _, err := tv.UndoFix(keys); err != nil {
		t.Fatal(err)
	}
	flush(t, desk, tv)
	if got := total(desk, keys); got != 1860 {
		t.Errorf("after undoing both = %d", got)
	}
	if fixes := tv.Fixes(keys); len(fixes) != 0 {
		t.Errorf("tv fixes left: %+v", fixes)
	}
}

func TestCorrectionsStayWithinLimits(t *testing.T) {
	dir := t.TempDir()
	desk, tv := open(t, dir, "desk"), open(t, dir, "tv")
	keys := []string{"steam:10"}
	desk.AddPlaytime("steam:10", "", 100)
	tv.AddPlaytime("steam:10", "", 50)
	flush(t, desk, tv)

	// Taking away more than was played stops at 0.
	f, err := desk.AddTotal(keys, "", -1000)
	if err != nil || f.Old != 150 || f.New != 0 {
		t.Fatalf("add -1000: %+v %v", f, err)
	}
	flush(t, desk)
	if got := total(tv, keys); got != 0 {
		t.Errorf("total = %d", got)
	}
	// The TV corrects too, from what it sees: 0.
	if _, err := tv.SetTotal(keys, "", 0); err != nil {
		t.Fatal(err)
	}
	// The desk's correction undone puts back only what it took (150): the
	// TV's own correction meant nothing, so the total is 150 again.
	if _, err := desk.UndoFix(keys); err != nil {
		t.Fatal(err)
	}
	flush(t, desk, tv)
	if got := total(tv, keys); got != 150 {
		t.Errorf("after undo = %d", got)
	}
	// Set works from the total before limits: when corrections took it below
	// 0, the set value is still exactly what shows.
	desk.mine.Games["steam:10"].Adjust = -500
	if got := total(desk, keys); got != 0 {
		t.Fatalf("raw below 0 shows %d", got)
	}
	if _, err := desk.SetTotal(keys, "", 90); err != nil {
		t.Fatal(err)
	}
	if got := total(desk, keys); got != 90 {
		t.Errorf("set from below 0 = %d", got)
	}
	// And never above the maximum.
	if f, _ := desk.AddTotal(keys, "", MaxPlaytime); f.New != MaxPlaytime || total(desk, keys) != MaxPlaytime {
		t.Errorf("above max: %+v, %d", f, total(desk, keys))
	}
}

func TestFixesAreCapped(t *testing.T) {
	s := open(t, t.TempDir(), "desk")
	keys := []string{"k"}
	for i := 1; i <= maxFixes+10; i++ {
		if _, err := s.SetTotal(keys, "", int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	fixes := s.Fixes(keys)
	if len(fixes) != maxFixes || fixes[0].New != 11 || fixes[len(fixes)-1].New != maxFixes+10 {
		t.Errorf("%d fixes, first %+v", len(fixes), fixes[0])
	}
	if got := total(s, keys); got != maxFixes+10 {
		t.Errorf("total = %d", got)
	}
}

func TestCorrectionsNeedAKeyAndAReadableFile(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir, "desk")
	if _, err := s.SetTotal(nil, "", 10); err == nil {
		t.Error("no key accepted")
	}
	if _, err := s.UndoFix([]string{"k"}); !errors.Is(err, ErrNoFix) {
		t.Errorf("undo with nothing: %v", err)
	}
	// A file from a newer Seaglass isn't written over.
	p := filepath.Join(dir, "anna", "desk.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"version":99,"games":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = s.SetOwner("anna")
	if _, err := s.AddTotal([]string{"k"}, "", 10); err == nil {
		t.Error("corrected an unreadable file")
	}
}

// Corrections move from the shared file to the first account with the
// rest of what was played, and files from before corrections load as they
// were.
func TestCorrectionsMergeAndOldFilesLoad(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "anna", "tv.json")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte(`{"version":1,"pc":"tv","updated":1,"games":{"k":{"title":"G","playtime":70,"lastPlayed":5}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir, "desk")
	s.AddPlaytime("k", "G", 30)
	if _, err := s.SetTotal([]string{"k"}, "G", 100); err != nil { // shared sees only its 30
		t.Fatal(err)
	}
	flush(t, s)
	if _, err := s.SetOwner("anna"); err != nil {
		t.Fatal(err)
	}
	pt, lp := s.Merged().Game([]string{"k"})
	if pt != 170 || lp != 5 {
		t.Errorf("anna: %d, %d", pt, lp)
	}
	if fixes := s.Fixes([]string{"k"}); len(fixes) != 1 {
		t.Errorf("fixes after merge: %+v", fixes)
	}
}
