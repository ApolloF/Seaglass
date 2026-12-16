package profile

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Game is a game's total over keys (every key its play may be recorded
// under) and its last play. The total is the time played on every PC plus
// every PC's corrections, kept within 0 and MaxPlaytime.
func (m Merged) Game(keys []string) (playtime, lastPlayed int64) {
	for _, k := range keys {
		lastPlayed = max(lastPlayed, m.Games[k].LastPlayed)
	}
	return clampTotal(m.raw(keys)), lastPlayed
}

// raw is a game's total over keys before it's kept within limits.
func (m Merged) raw(keys []string) int64 {
	var pt, adj int64
	for _, k := range keys {
		t := m.Games[k]
		pt, adj = pt+t.Playtime, adj+t.Adjust
	}
	return pt + adj
}

func clampTotal(v int64) int64  { return min(max(v, 0), MaxPlaytime) }
func clampAdjust(v int64) int64 { return min(max(v, -maxAdjust), maxAdjust) }

// keepFixes adds fixes to list, oldest first, keeping the newest maxFixes.
func keepFixes(list []Fix, fixes ...Fix) []Fix {
	out := append(slices.Clone(list), fixes...)
	slices.SortStableFunc(out, func(a, b Fix) int {
		switch {
		case a.At < b.At:
			return -1
		case a.At > b.At:
			return 1
		}
		return 0
	})
	for i := range out {
		out[i].Old, out[i].New = clampTotal(out[i].Old), clampTotal(out[i].New)
	}
	if len(out) > maxFixes {
		out = out[len(out)-maxFixes:]
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ErrNoFix means this PC made no correction to undo.
var ErrNoFix = errors.New("no correction made on this PC")

// SetTotal corrects a game's total playtime (over keys, as Merged.Game
// counts it) to n seconds. The correction goes to keys[0] in this PC's
// file, so it reaches the owner's other PCs, and can be undone here.
func (s *Store) SetTotal(keys []string, title string, n int64) (Fix, error) {
	return s.correct(keys, title, func(int64) int64 { return n })
}

// AddTotal adds d seconds (negative: takes them away) to a game's total
// playtime, which stays at least 0.
func (s *Store) AddTotal(keys []string, title string, d int64) (Fix, error) {
	return s.correct(keys, title, func(cur int64) int64 {
		if d > 0 && cur > MaxPlaytime-d {
			return MaxPlaytime
		}
		return cur + d
	})
}

func (s *Store) correct(keys []string, title string, next func(cur int64) int64) (Fix, error) {
	if len(keys) == 0 || !validKey(keys[0]) {
		return Fix{}, errors.New("this game has no name to record its playtime under")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return Fix{}, fmt.Errorf("this PC's profile file can't be read: %w", s.err)
	}
	raw := s.mergedLocked().raw(keys)
	cur := clampTotal(raw)
	n := clampTotal(next(cur))
	f := Fix{At: time.Now().Unix(), Old: cur, New: n}
	if n == cur {
		return f, nil
	}
	g := s.mine.game(keys[0], title)
	// From the total before limits, so the total is n exactly, also when
	// corrections elsewhere had taken it below 0.
	g.Adjust = clampAdjust(g.Adjust + n - raw)
	g.Fixes = keepFixes(g.Fixes, f)
	s.dirty = true
	s.scheduleLocked(saveDelay)
	return f, nil
}

// UndoFix takes back the last correction this PC made to a game (over
// keys). Corrections made on other PCs can only be undone there.
func (s *Store) UndoFix(keys []string) (Fix, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return Fix{}, fmt.Errorf("this PC's profile file can't be read: %w", s.err)
	}
	var in *Game
	at := -1
	for _, k := range keys {
		g := s.mine.Games[k]
		if g == nil {
			continue
		}
		for i, f := range g.Fixes {
			if in == nil || f.At >= in.Fixes[at].At {
				in, at = g, i
			}
		}
	}
	if in == nil {
		return Fix{}, ErrNoFix
	}
	f := in.Fixes[at]
	in.Adjust = clampAdjust(in.Adjust - (f.New - f.Old))
	in.Fixes = slices.Delete(in.Fixes, at, at+1)
	if len(in.Fixes) == 0 {
		in.Fixes = nil
	}
	s.dirty = true
	s.scheduleLocked(saveDelay)
	return f, nil
}

// Fixes are the corrections this PC made to a game (over keys) that can
// still be undone, oldest first.
func (s *Store) Fixes(keys []string) []Fix {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Fix
	for _, k := range keys {
		if g := s.mine.Games[k]; g != nil {
			out = keepFixes(out, g.Fixes...)
		}
	}
	if out == nil {
		out = []Fix{}
	}
	return out
}
