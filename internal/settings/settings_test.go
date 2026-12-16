package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A new install sees the welcome; someone updating from before it
// existed doesn't.
func TestWelcomed(t *testing.T) {
	dir := t.TempDir()
	if Open(filepath.Join(dir, "none.json")).Get().Welcomed {
		t.Error("a first start is welcomed already")
	}
	old := filepath.Join(dir, "old.json")
	if err := os.WriteFile(old, []byte(`{"theme":"dark"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !Open(old).Get().Welcomed {
		t.Error("settings from before the welcome should count as welcomed")
	}
	fresh := filepath.Join(dir, "fresh.json")
	if err := os.WriteFile(fresh, []byte(`{"theme":"dark","welcomed":false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if Open(fresh).Get().Welcomed {
		t.Error("an unfinished welcome should show again")
	}
}

// Only libraries the interface knows can be hidden, each once.
func TestHiddenSources(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "settings.json"))
	if got := s.Get().HiddenSources; got == nil || len(got) != 0 {
		t.Fatalf("new settings hide %v", got)
	}
	v := s.Get()
	v.HiddenSources = []string{"epic", "nope", "epic", "external"}
	got, err := s.Set(v)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.HiddenSources) != 2 || got.HiddenSources[0] != "epic" || got.HiddenSources[1] != "external" {
		t.Errorf("hidden sources = %v, want [epic external]", got.HiddenSources)
	}
}

// Achievements are on for everyone, updaters included; hidden ones stay hidden.
func TestAchievementDefaults(t *testing.T) {
	old := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(old, []byte(`{"theme":"dark"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := Open(old).Get(); !v.Achievements || v.ShowHiddenAchievements {
		t.Errorf("achievements %v, hidden shown %v", v.Achievements, v.ShowHiddenAchievements)
	}
}

func TestAskWhoPlaysOff(t *testing.T) {
	if Defaults().AskWhoPlays {
		t.Error("asking who's playing is on by default")
	}
}

func TestPortable(t *testing.T) {
	a := Defaults()
	a.Theme, a.Glyphs, a.HiddenSources, a.Folders, a.StartInBigPicture = "light", "xbox", []string{"epic"}, []string{`D:\Games`}, true
	a.AskWhoPlays = true // a PC people take turns on
	b, err := json.Marshal(a.Portable())
	if err != nil {
		t.Fatal(err)
	}
	got, err := Defaults().WithPortable(b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "light" || got.Glyphs != "xbox" || len(got.HiddenSources) != 1 {
		t.Fatalf("not taken: %+v", got)
	}
	if len(got.Folders) != 0 || got.StartInBigPicture || got.AskWhoPlays {
		t.Fatalf("the PC's own settings changed: %+v", got)
	}
	// Bad values from another PC are normalised.
	got, _ = Defaults().WithPortable([]byte(`{"theme":"neon","syncWait":7}`))
	if got.Theme != "system" || got.SyncWait != 60 {
		t.Fatalf("not normalised: %+v", got)
	}
}

// Settings from before v1.9 called external copies unofficial.
func TestLegacyUnofficial(t *testing.T) {
	old := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(old, []byte(`{"detectUnofficial":false,"hiddenSources":["unofficial","steam"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	v := Open(old).Get()
	if v.DetectExternal {
		t.Error("detectUnofficial false was lost")
	}
	if len(v.HiddenSources) != 2 || v.HiddenSources[0] != "external" || v.HiddenSources[1] != "steam" {
		t.Errorf("hidden sources = %v, want [external steam]", v.HiddenSources)
	}
	got, err := Defaults().WithPortable([]byte(`{"detectUnofficial":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.DetectExternal {
		t.Error("an older PC's detectUnofficial false was lost")
	}
	if got, _ := Defaults().WithPortable([]byte(`{"detectUnofficial":false,"detectExternal":true}`)); !got.DetectExternal {
		t.Error("detectExternal should win over detectUnofficial")
	}
}

// A settings file cut short (a power cut while saving) is set aside and
// the copy from the last good start is used, not the defaults.
func TestDamagedFileFallsBackToBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	s := Open(path)
	v := s.Get()
	v.Theme, v.Folders = "light", []string{`D:\Games`}
	if _, err := s.Set(v); err != nil {
		t.Fatal(err)
	}
	Open(path) // a good start keeps a backup
	if err := os.WriteFile(path, []byte(`{"theme":"li`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Open(path).Get()
	if got.Theme != "light" || len(got.Folders) != 1 {
		t.Errorf("after damage: theme %q, folders %v", got.Theme, got.Folders)
	}
	if broken, _ := filepath.Glob(path + ".broken-*"); len(broken) != 1 {
		t.Errorf("the damaged file wasn't set aside: %v", broken)
	}
}

// The controller translator and hiding are per PC (the drivers are), on
// for settings saved before they existed, and an unknown translator falls
// back to Seaglass's own.
func TestControllerTranslatorSettings(t *testing.T) {
	old := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(old, []byte(`{"theme":"dark","padTranslator":"ds4windows"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := Open(old).Get(); v.PadTranslator != "seaglass" || !v.HidePadWhilePlaying {
		t.Errorf("translator %q, hide %v", v.PadTranslator, v.HidePadWhilePlaying)
	}
	a := Defaults()
	a.PadTranslator, a.HidePadWhilePlaying = "steam", false
	b, err := json.Marshal(a.Portable())
	if err != nil {
		t.Fatal(err)
	}
	got, err := Defaults().WithPortable(b)
	if err != nil {
		t.Fatal(err)
	}
	if got.PadTranslator != "seaglass" || !got.HidePadWhilePlaying {
		t.Errorf("another PC's controller settings were taken: %q %v", got.PadTranslator, got.HidePadWhilePlaying)
	}
	steam := Defaults()
	steam.PadTranslator = "steam"
	if normalize(steam).PadTranslator != "steam" {
		t.Error("steam isn't kept")
	}
}

// Console games are a new library: on for settings saved before it
// existed, per PC, and its library can be hidden like the others.
func TestEmulatedGamesSettings(t *testing.T) {
	old := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(old, []byte(`{"detectExternal":false,"hiddenSources":["emulated"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	v := Open(old).Get()
	if !v.DetectEmulators || len(v.HiddenSources) != 1 || v.HiddenSources[0] != "emulated" {
		t.Fatalf("got %+v", v)
	}
	off := Defaults()
	off.DetectEmulators = false
	b, _ := json.Marshal(off.Portable())
	if got, _ := Defaults().WithPortable(b); !got.DetectEmulators {
		t.Fatal("another PC turned this PC's emulators off")
	}
}

// A Seaglass older than console games drops "emulated" from the hidden
// sources it sends: console games hidden here stay hidden. One that knows
// them shows or hides them on every PC.
func TestHiddenConsolesSurviveAnOlderPC(t *testing.T) {
	here := Defaults()
	here.HiddenSources = []string{"emulated", "gog"}
	old := []byte(`{"hiddenSources":["steam"],"theme":"dark"}`)
	got, err := here.WithPortable(old)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.HiddenSources, []string{"steam", "emulated"}) {
		t.Fatalf("hidden %v", got.HiddenSources)
	}
	shown := Defaults()
	shown.HiddenSources = []string{"epic"}
	b, _ := json.Marshal(shown.Portable())
	if got, _ := here.WithPortable(b); !slices.Equal(got.HiddenSources, []string{"epic"}) {
		t.Fatalf("shown on the other PC: %v", got.HiddenSources)
	}
	b, _ = json.Marshal(here.Portable())
	if got, _ := Defaults().WithPortable(b); !slices.Contains(got.HiddenSources, "emulated") {
		t.Fatalf("hidden on the other PC: %v", got.HiddenSources)
	}
}

// The command-line tool reads the control switch without touching the
// file: a broken file stays where it is (Open would move it aside).
func TestControlOffOnlyReads(t *testing.T) {
	dir := t.TempDir()
	if ControlOff(filepath.Join(dir, "missing.json")) {
		t.Error("a missing file turns control off")
	}
	off := filepath.Join(dir, "off.json")
	if err := os.WriteFile(off, []byte(`{"theme":"dark","noControlAPI":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !ControlOff(off) {
		t.Error("the switch wasn't read")
	}
	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte(`{not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if ControlOff(broken) {
		t.Error("a broken file turns control off")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("files changed: %d", len(entries))
	}
	if Open(filepath.Join(dir, "new.json")).Get().NoControlAPI {
		t.Error("control is off by default")
	}
}
