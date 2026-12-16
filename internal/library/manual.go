package library

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Manual is the source of games added by hand (through the control pipe):
// scans and store accounts never change or uninstall them.
const (
	Manual      = "manual"
	ManualLabel = "Added by hand"
)

// manualPrefix starts the key of a game added by hand; the rest is its
// program's path, lower-cased.
const manualPrefix = "manual:"

// ManualKey is the library key of a game added by hand that starts program.
func ManualKey(program string) string {
	return manualPrefix + strings.ToLower(filepath.Clean(program))
}

// IsManual reports whether a game was added by hand.
func (g *Game) IsManual() bool { return g.Source == Manual }

// ErrNotManual is the refusal to remove a game a scan or store found.
var ErrNotManual = errors.New("only games added by hand can be removed; use game set --hidden on")

// AddManual adds a game by hand: f's Exe starts it, f's Dir is its folder
// (the program's folder when empty). It refuses a folder a found game
// already has, and a program another game added by hand already starts.
func (s *Store) AddManual(f Found, quitArgs string, now time.Time) (Game, error) {
	if f.Exe == "" || f.Title == "" {
		return Game{}, errors.New("a game needs a name and a program")
	}
	f.Exe = filepath.Clean(f.Exe)
	if f.Dir == "" {
		f.Dir = filepath.Dir(f.Exe)
	}
	f.Dir = filepath.Clean(f.Dir)
	key := ManualKey(f.Exe)
	s.mu.Lock()
	defer s.mu.Unlock()
	if o := s.byKey[key]; o != nil {
		return Game{}, alreadyIn(o, "")
	}
	for _, o := range s.games {
		switch {
		case o.IsManual() && strings.EqualFold(o.Exe, f.Exe):
			return Game{}, alreadyIn(o, "")
		case !o.IsManual() && o.Dir != "" && strings.EqualFold(filepath.Clean(o.Dir), f.Dir):
			return Game{}, alreadyIn(o, ": use game launch")
		}
	}
	ts := now.Unix()
	g := &Game{
		ID: s.next, Key: key, Title: f.Title, SortTitle: f.SortTitle,
		Source: Manual, SourceLabel: ManualLabel, Installed: true,
		Dir: f.Dir, Exe: f.Exe, Args: f.Args, WorkDir: f.Dir, QuitArgs: quitArgs,
		UserExe: true, UserArgs: true,
		How: ManualLabel, MatchHow: ManualLabel, Confidence: 100,
		AddedAt: ts, SeenAt: ts,
	}
	s.next++
	s.games[g.ID] = g
	s.byKey[key] = g
	s.scheduleSaveLocked()
	return copyGame(g), nil
}

func alreadyIn(g *Game, hint string) error {
	return fmt.Errorf("already in the library as %d %s%s", g.ID, g.DisplayTitle(), hint)
}

// SetManualProgram makes program start a game added by hand, which also
// becomes its key. Other games are left alone (their key is their folder).
func (s *Store) SetManualProgram(id int64, program string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.games[id]
	if !ok {
		return ErrNotFound
	}
	if !g.IsManual() {
		return nil
	}
	key := ManualKey(program)
	if key == g.Key {
		return nil
	}
	if o := s.byKey[key]; o != nil {
		return alreadyIn(o, "")
	}
	delete(s.byKey, g.Key)
	g.Key = key
	s.byKey[key] = g
	s.scheduleSaveLocked()
	return nil
}

// RemoveManual removes a game added by hand from the library.
func (s *Store) RemoveManual(id int64) (Game, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.games[id]
	if !ok {
		return Game{}, ErrNotFound
	}
	if !g.IsManual() {
		return Game{}, ErrNotManual
	}
	s.dropLocked(g)
	s.scheduleSaveLocked()
	return copyGame(g), nil
}

// UserMeta is what the user set about a game in place of its store
// metadata. Refreshes and rematches never touch it; an empty field means
// the store's.
type UserMeta struct {
	Description string   `json:"description,omitempty"`
	Developers  []string `json:"developers,omitempty"`
	Publishers  []string `json:"publishers,omitempty"`
	Genres      []string `json:"genres,omitempty"`
	ReleaseDate string   `json:"releaseDate,omitempty"` // YYYY-MM-DD
}

// Empty reports whether u overrides nothing.
func (u *UserMeta) Empty() bool {
	return u == nil || u.Description == "" && len(u.Developers) == 0 && len(u.Publishers) == 0 && len(u.Genres) == 0 && u.ReleaseDate == ""
}

// WithUser returns g with what the user set shown over its store
// metadata, the way the interface and the control pipe see it. g is a
// copy (from Games or Get), so its Meta can be replaced.
func (g Game) WithUser() Game {
	u := g.User
	if u.Empty() {
		return g
	}
	var m Meta
	if g.Meta != nil {
		m = *g.Meta
	}
	if u.Description != "" {
		m.Description = u.Description
	}
	if len(u.Developers) > 0 {
		m.Developers = append([]string(nil), u.Developers...)
	}
	if len(u.Publishers) > 0 {
		m.Publishers = append([]string(nil), u.Publishers...)
	}
	if len(u.Genres) > 0 {
		m.Genres = append([]string(nil), u.Genres...)
	}
	if u.ReleaseDate != "" {
		m.ReleaseDate = u.ReleaseDate
		if y, err := strconv.Atoi(u.ReleaseDate[:min(4, len(u.ReleaseDate))]); err == nil {
			m.ReleaseYear = y
		}
	}
	g.Meta = &m
	return g
}
