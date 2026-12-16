// Package settings stores Seaglass's preferences in %APPDATA%\Seaglass\settings.json.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ApolloF/Seaglass/internal/platform"
)

// Settings are the user's preferences. New fields get their default when
// an older settings file doesn't have them.
type Settings struct {
	// Library
	Folders        []string `json:"folders"`        // extra folders whose subfolders are games
	AutoFolders    bool     `json:"autoFolders"`    // also look in common game folders on every drive
	DetectExternal bool     `json:"detectExternal"` // recognise games on Steam API emulators and from repacks
	// DetectEmulators adds the console games of emulators installed here
	// (RPCS3, Dolphin, Cemu). Per PC, like the emulators.
	DetectEmulators  bool     `json:"detectEmulators"`
	ReviewUncertain  bool     `json:"reviewUncertain"`  // keep low-confidence matches in New on this PC for a check
	ShowNotInstalled bool     `json:"showNotInstalled"` // list games that aren't installed (anymore)
	ShowOwned        bool     `json:"showOwned"`        // list games connected store accounts own but aren't installed
	OwnedGOG         bool     `json:"ownedGOG"`         // read GOG Galaxy's library for owned games
	HiddenSources    []string `json:"hiddenSources"`    // libraries whose games aren't shown (steam, epic, …, external, folder)

	// Appearance
	Theme            string `json:"theme"`            // system, dark, light (desktop mode)
	BigPictureLayout string `json:"bigPictureLayout"` // deck, console, orbit

	// Big picture and controller
	OpenBigPictureOnController bool   `json:"openBigPictureOnController"`
	StartInBigPicture          bool   `json:"startInBigPicture"`
	Sounds                     bool   `json:"sounds"`
	Haptics                    bool   `json:"haptics"`
	Lightbar                   bool   `json:"lightbar"`
	PSButton                   bool   `json:"psButton"`
	Glyphs                     string `json:"glyphs"` // auto, playstation, xbox

	// While playing
	CloseWhilePlaying bool   `json:"closeWhilePlaying"` // close the interface while a game runs (frees its memory)
	PadWhilePlaying   string `json:"padWhilePlaying"`   // listen (PS button opens the overlay), off (release the controller)
	NoticeExternal    bool   `json:"noticeExternal"`    // follow games started outside Seaglass (playtime, controller)
	// PadTranslator turns a PlayStation controller into an Xbox one for
	// games that only know Xbox controllers: "seaglass" (its own virtual
	// controller, once ViGEmBus is set up) or "steam" (Steam Input). Per PC,
	// like the drivers it depends on.
	PadTranslator string `json:"padTranslator"`
	// HidePadWhilePlaying hides the real controller from the game while
	// Seaglass's virtual one stands in for it (needs HidHide). Per PC.
	HidePadWhilePlaying bool `json:"hidePadWhilePlaying"`

	// Saves, through Syncer
	SyncSavesBefore  bool `json:"syncSavesBefore"`  // sync a game's saves before it starts
	BackupSavesAfter bool `json:"backupSavesAfter"` // back its saves up after it exits
	SyncWait         int  `json:"syncWait"`         // seconds to wait for a sync before playing
	StartSyncer      bool `json:"startSyncer"`      // start Syncer (without its window) when it isn't running
	SyncProfile      bool `json:"syncProfile"`      // Syncer syncs playtime, achievements and settings between PCs
	SameSettings     bool `json:"sameSettings"`     // take the settings saved last on another PC (see Portable)
	AskWhoPlays      bool `json:"askWhoPlays"`      // with several Syncer accounts, ask who's playing before a game starts

	// Achievements
	Achievements           bool `json:"achievements"`           // show achievements (read from stores and emulator files)
	ShowHiddenAchievements bool `json:"showHiddenAchievements"` // show hidden achievements before they're unlocked (spoilers)

	// Updates
	AutoUpdate bool `json:"autoUpdate"` // check GitHub for new versions and install them on the next start or while idle in the tray

	// NoControlAPI closes the control pipe scripts and other programs use
	// (seaglass-cli). Per PC: it's about what runs on this one.
	NoControlAPI bool `json:"noControlAPI"`

	// Welcomed: the first-start welcome was seen (or skipped).
	Welcomed bool `json:"welcomed"`
}

// Sources are the libraries that can be hidden, as the interface groups
// games: by store, then external copies, standalone installs, folders and
// console games on emulators.
var Sources = map[string]bool{
	"steam": true, "epic": true, "gog": true, "ea": true, "ubisoft": true, "battlenet": true, "xbox": true,
	"external": true, "standalone": true, "folder": true, "emulated": true, "manual": true,
}

// Defaults are the settings on first start.
func Defaults() Settings {
	return Settings{
		Folders: []string{}, HiddenSources: []string{}, AutoFolders: true, DetectExternal: true, DetectEmulators: true, ReviewUncertain: true,
		Theme: "system", BigPictureLayout: "deck",
		OpenBigPictureOnController: true, Haptics: true, Lightbar: true, PSButton: true, Glyphs: "auto",
		CloseWhilePlaying: true, PadWhilePlaying: "listen", NoticeExternal: true,
		PadTranslator: "seaglass", HidePadWhilePlaying: true,
		SyncSavesBefore: true, BackupSavesAfter: true, SyncWait: 60, StartSyncer: true,
		SyncProfile: true, SameSettings: true,
		AutoUpdate: true, Achievements: true,
	}
}

// Portable are the settings that go with a person to their other PCs.
// What depends on the PC stays: its game folders and stores, whether it
// starts in big picture (a TV, not a desk), whether it asks who's playing
// (a PC several people share), and the welcome.
type Portable struct {
	DetectExternal         bool     `json:"detectExternal"`
	ReviewUncertain        bool     `json:"reviewUncertain"`
	ShowNotInstalled       bool     `json:"showNotInstalled"`
	ShowOwned              bool     `json:"showOwned"`
	HiddenSources          []string `json:"hiddenSources"`
	Theme                  string   `json:"theme"`
	BigPictureLayout       string   `json:"bigPictureLayout"`
	Sounds                 bool     `json:"sounds"`
	Haptics                bool     `json:"haptics"`
	Lightbar               bool     `json:"lightbar"`
	PSButton               bool     `json:"psButton"`
	Glyphs                 string   `json:"glyphs"`
	CloseWhilePlaying      bool     `json:"closeWhilePlaying"`
	PadWhilePlaying        string   `json:"padWhilePlaying"`
	NoticeExternal         bool     `json:"noticeExternal"`
	SyncSavesBefore        bool     `json:"syncSavesBefore"`
	BackupSavesAfter       bool     `json:"backupSavesAfter"`
	SyncWait               int      `json:"syncWait"`
	Achievements           bool     `json:"achievements"`
	ShowHiddenAchievements bool     `json:"showHiddenAchievements"`
	AutoUpdate             bool     `json:"autoUpdate"`
	// HideConsoles says whether "emulated" is in HiddenSources. A Seaglass
	// older than console games drops it from the list, and doesn't send
	// this: then the console games stay hidden or shown as they were.
	HideConsoles bool `json:"hideConsoles"`
}

// Portable returns the settings that go with a person.
func (v Settings) Portable() Portable {
	return Portable{
		DetectExternal: v.DetectExternal, ReviewUncertain: v.ReviewUncertain, ShowNotInstalled: v.ShowNotInstalled,
		ShowOwned: v.ShowOwned, HiddenSources: append([]string{}, v.HiddenSources...), Theme: v.Theme,
		BigPictureLayout: v.BigPictureLayout, Sounds: v.Sounds, Haptics: v.Haptics, Lightbar: v.Lightbar,
		PSButton: v.PSButton, Glyphs: v.Glyphs, CloseWhilePlaying: v.CloseWhilePlaying, PadWhilePlaying: v.PadWhilePlaying,
		NoticeExternal: v.NoticeExternal, SyncSavesBefore: v.SyncSavesBefore, BackupSavesAfter: v.BackupSavesAfter,
		SyncWait: v.SyncWait, Achievements: v.Achievements,
		ShowHiddenAchievements: v.ShowHiddenAchievements, AutoUpdate: v.AutoUpdate,
		HideConsoles: slices.Contains(v.HiddenSources, consoles),
	}
}

// consoles is the source of console games on emulators.
const consoles = "emulated"

// WithPortable returns v with another PC's portable settings, given as
// JSON. Settings the JSON doesn't have (an older Seaglass saved it) stay
// as they are.
func (v Settings) WithPortable(b []byte) (Settings, error) {
	p := v.Portable()
	if err := json.Unmarshal(b, &p); err != nil {
		return v, err
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(b, &keys) == nil {
		legacyExternal(&p.DetectExternal, keys)
	}
	if _, ok := keys["hideConsoles"]; !ok {
		p.HideConsoles = slices.Contains(v.HiddenSources, consoles)
	}
	p.HiddenSources = slices.DeleteFunc(slices.Clone(p.HiddenSources), func(s string) bool { return s == consoles })
	if p.HideConsoles {
		p.HiddenSources = append(p.HiddenSources, consoles)
	}
	v.DetectExternal, v.ReviewUncertain, v.ShowNotInstalled = p.DetectExternal, p.ReviewUncertain, p.ShowNotInstalled
	v.ShowOwned, v.HiddenSources, v.Theme = p.ShowOwned, p.HiddenSources, p.Theme
	v.BigPictureLayout, v.Sounds, v.Haptics, v.Lightbar = p.BigPictureLayout, p.Sounds, p.Haptics, p.Lightbar
	v.PSButton, v.Glyphs, v.CloseWhilePlaying, v.PadWhilePlaying = p.PSButton, p.Glyphs, p.CloseWhilePlaying, p.PadWhilePlaying
	v.NoticeExternal, v.SyncSavesBefore, v.BackupSavesAfter = p.NoticeExternal, p.SyncSavesBefore, p.BackupSavesAfter
	v.SyncWait, v.Achievements = p.SyncWait, p.Achievements
	v.ShowHiddenAchievements, v.AutoUpdate = p.ShowHiddenAchievements, p.AutoUpdate
	return normalize(v), nil
}

// Store loads and saves settings. Safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
	cur  Settings
}

// Open reads the settings file (defaults when missing). A damaged file
// (cut short by a power cut) is set aside and the copy from the last
// good start is used, so the folders and choices aren't lost to defaults.
func Open(path string) *Store {
	s := &Store{path: path, cur: Defaults()}
	for _, p := range []string{path, path + ".bak"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		v := Defaults()
		if json.Unmarshal(b, &v) != nil {
			if p == path {
				_ = os.Rename(path, path+".broken-"+time.Now().Format("20060102-150405"))
			}
			continue
		}
		if p == path {
			_ = writeAtomic(path+".bak", b)
		}
		// Settings saved before the welcome existed belong to someone
		// who has used Seaglass already.
		var keys map[string]json.RawMessage
		if json.Unmarshal(b, &keys) == nil {
			if _, ok := keys["welcomed"]; !ok {
				v.Welcomed = true
			}
			legacyExternal(&v.DetectExternal, keys)
		}
		s.cur = normalize(v)
		break
	}
	return s
}

// ControlOff reports whether the settings file at path turns the control
// pipe off. It only reads: a missing or unreadable file counts as on (the
// pipe itself has the last word), and nothing is renamed or rewritten the
// way Open does, so a command-line tool can check without side effects.
func ControlOff(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var v struct {
		NoControlAPI bool `json:"noControlAPI"`
	}
	return json.Unmarshal(b, &v) == nil && v.NoControlAPI
}

// DefaultPath is %APPDATA%\Seaglass\settings.json.
func DefaultPath() string { return filepath.Join(platform.AppDir(), "settings.json") }

// Get returns the current settings.
func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cur
	c.Folders = append([]string{}, s.cur.Folders...)
	c.HiddenSources = append([]string{}, s.cur.HiddenSources...)
	return c
}

// Set validates, stores and saves new settings, returning what was saved.
func (s *Store) Set(v Settings) (Settings, error) {
	v = normalize(v)
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return s.Get(), err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeAtomic(s.path, b); err != nil {
		return s.cur, err
	}
	s.cur = v
	return v, nil
}

// legacyExternal reads detectUnofficial, the name before v1.9, when the
// JSON (an older settings file, or another PC's older Seaglass) has no
// detectExternal.
func legacyExternal(detect *bool, keys map[string]json.RawMessage) {
	if _, ok := keys["detectExternal"]; ok {
		return
	}
	if raw, ok := keys["detectUnofficial"]; ok {
		_ = json.Unmarshal(raw, detect)
	}
}

func normalize(v Settings) Settings {
	var folders []string
	seen := map[string]bool{}
	for _, f := range v.Folders {
		f = filepath.Clean(strings.TrimSpace(f))
		if !filepath.IsAbs(f) || filepath.Dir(f) == f || seen[platform.Key(f)] {
			continue // drive roots would make every folder a "game"
		}
		seen[platform.Key(f)] = true
		folders = append(folders, f)
	}
	if folders == nil {
		folders = []string{}
	}
	v.Folders = folders
	hidden := []string{}
	for _, id := range v.HiddenSources {
		if id == "unofficial" { // its name before v1.9
			id = "external"
		}
		if Sources[id] && !slices.Contains(hidden, id) {
			hidden = append(hidden, id)
		}
	}
	v.HiddenSources = hidden
	switch v.Theme {
	case "system", "dark", "light":
	default:
		v.Theme = "system"
	}
	switch v.SyncWait {
	case 30, 60, 150, 300:
	default:
		v.SyncWait = 60
	}
	switch v.BigPictureLayout {
	case "deck", "console", "orbit":
	default:
		v.BigPictureLayout = "deck"
	}
	switch v.PadWhilePlaying {
	case "listen", "off":
	default:
		v.PadWhilePlaying = "listen"
	}
	switch v.PadTranslator {
	case "seaglass", "steam":
	default:
		v.PadTranslator = "seaglass"
	}
	switch v.Glyphs {
	case "auto", "playstation", "xbox":
	default:
		v.Glyphs = "auto"
	}
	return v
}

// writeAtomic writes through a flushed temporary file, so a power cut
// leaves the old file or the new one, never half of one.
func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
