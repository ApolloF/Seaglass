package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"

	"github.com/ApolloF/Seaglass/internal/launch"
	"github.com/ApolloF/Seaglass/internal/library"
	"github.com/ApolloF/Seaglass/internal/profile"
	"github.com/ApolloF/Seaglass/internal/syncer"
	"github.com/ApolloF/Seaglass/internal/syncer/syncertest"
)

// testAPI is the control pipe's methods on a core with a library (one
// Steam game, "X", app 7), settings and a profile in dir.
func testAPI(t *testing.T) (*controlAPI, *Core, string) {
	t.Helper()
	dir := t.TempDir()
	c := testProfileCore(t, dir, "desk")
	c.Version = "v9.9.9"
	c.Launch = launch.NewManager(nil)
	c.meta = &metaWorker{c: c, queued: map[int64]bool{}, failed: map[int64]time.Time{}, wake: make(chan struct{}, 1)}
	a := newControlAPI(c, "", true)
	a.playing = func() int64 { return 0 }
	stand(t, &artDir, func() string { return filepath.Join(dir, "art") })
	stand(t, &syncerInstalled, func() (string, bool) { return "", false })
	return a, c, dir
}

// stand puts v in place of *p until the test ends.
func stand[T any](t *testing.T, p *T, v T) {
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

// rpc calls a method with params and decodes its result into out.
func rpc(t *testing.T, a *controlAPI, method string, params any, out any) *rpcError {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	res, rerr := a.call(context.Background(), method, raw)
	if rerr != nil {
		return rerr
	}
	if out != nil {
		// Into an empty value: fields the answer leaves out stay empty.
		v := reflect.ValueOf(out).Elem()
		v.Set(reflect.Zero(v.Type()))
		b, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatal(err)
		}
	}
	return nil
}

func wantCode(t *testing.T, what string, rerr *rpcError, code int) {
	t.Helper()
	if rerr == nil || rerr.Code != code {
		t.Errorf("%s: %+v, want code %d", what, rerr, code)
	}
}

func scanned(t *testing.T, c *Core) library.Game {
	t.Helper()
	for _, g := range c.Lib.Games() {
		if g.Title == "X" {
			return g
		}
	}
	t.Fatal("no X")
	return library.Game{}
}

// file writes a file in dir and returns its path.
func file(t *testing.T, dir, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// addManual adds a game started by a script in dir through the pipe.
func addManual(t *testing.T, a *controlAPI, dir string) library.Game {
	t.Helper()
	script := file(t, dir, `Portal\start.cmd`, []byte("@echo off"))
	var out apiAdded
	if rerr := rpc(t, a, "addGame", map[string]any{"name": "Figure Portal", "program": script, "args": "-boot"}, &out); rerr != nil {
		t.Fatal(rerr)
	}
	return out.Game
}

func TestAPIStatusAndGames(t *testing.T) {
	a, c, _ := testAPI(t)
	var st apiStatus
	if rerr := rpc(t, a, "status", nil, &st); rerr != nil || st.Protocol != 1 || st.Version != "v9.9.9" || st.Playing != 0 {
		t.Errorf("status %+v %v", st, rerr)
	}
	x := scanned(t, c)
	a.playing = func() int64 { return x.ID }
	if rpc(t, a, "status", nil, &st); st.Playing != x.ID {
		t.Errorf("playing = %d", st.Playing)
	}
	var games []library.Game
	if rerr := rpc(t, a, "games", nil, &games); rerr != nil || len(games) != 1 {
		t.Errorf("games %d %v", len(games), rerr)
	}
	var g library.Game
	if rerr := rpc(t, a, "game", map[string]any{"id": x.ID}, &g); rerr != nil || g.Title != "X" {
		t.Errorf("game %+v %v", g, rerr)
	}
	wantCode(t, "no id", rpc(t, a, "game", map[string]any{}, nil), rpcInvalidParams)
	wantCode(t, "unknown field", rpc(t, a, "game", map[string]any{"id": x.ID, "idd": 1}, nil), rpcInvalidParams)
	wantCode(t, "no such game", rpc(t, a, "game", map[string]any{"id": 999}, nil), rpcFailed)
	wantCode(t, "unknown method", rpc(t, a, "deleteEverything", nil, nil), rpcMethodNotFound)
	if rerr := rpc(t, a, "rescan", nil, nil); rerr != nil {
		t.Error(rerr)
	}
}

func TestAPIAddAndRemoveGame(t *testing.T) {
	a, c, dir := testAPI(t)
	g := addManual(t, a, dir)
	if g.Source != library.Manual || g.Exe != filepath.Join(dir, `Portal\start.cmd`) || g.Args != "-boot" || !g.Installed {
		t.Fatalf("added %+v", g)
	}
	if !c.meta.queued[g.ID] {
		t.Error("its details and art aren't fetched")
	}
	exe := file(t, dir, `Other\game.exe`, nil)
	txt := file(t, dir, `Other\readme.txt`, nil)
	for name, tc := range map[string]struct {
		p    map[string]any
		code int
	}{
		"no name":                       {map[string]any{"program": exe}, rpcInvalidParams},
		"no program":                    {map[string]any{"name": "A"}, rpcInvalidParams},
		"relative program":              {map[string]any{"name": "A", "program": `Other\game.exe`}, rpcInvalidParams},
		"relative folder":               {map[string]any{"name": "A", "program": exe, "folder": "Other"}, rpcInvalidParams},
		"two-line name":                 {map[string]any{"name": "A\nB", "program": exe}, rpcInvalidParams},
		"not a program":                 {map[string]any{"name": "A", "program": txt}, rpcFailed},
		"missing program":               {map[string]any{"name": "A", "program": filepath.Join(dir, "none.exe")}, rpcFailed},
		"missing folder":                {map[string]any{"name": "A", "program": exe, "folder": filepath.Join(dir, "none")}, rpcFailed},
		"same program":                  {map[string]any{"name": "Again", "program": g.Exe}, rpcFailed},
		"script & args":                 {map[string]any{"name": "A", "program": g.Exe + "x", "args": "a & b"}, rpcFailed},
		"quit args, game's own program": {map[string]any{"name": "A", "program": exe, "quitArgs": "-quit"}, rpcFailed},
	} {
		wantCode(t, name, rpc(t, a, "addGame", tc.p, nil), tc.code)
	}

	x := scanned(t, c)
	wantCode(t, "remove a scanned game", rpc(t, a, "removeGame", map[string]any{"id": x.ID}, nil), rpcFailed)
	a.playing = func() int64 { return g.ID }
	wantCode(t, "remove while it runs", rpc(t, a, "removeGame", map[string]any{"id": g.ID}, nil), rpcFailed)
	a.playing = func() int64 { return 0 }
	if rerr := rpc(t, a, "removeGame", map[string]any{"id": g.ID}, nil); rerr != nil {
		t.Fatal(rerr)
	}
	if _, ok := c.Lib.Get(g.ID); ok {
		t.Error("not removed")
	}
}

// The game is added whatever Syncer says about its saves.
func TestAPIAddGameWithSaves(t *testing.T) {
	a, _, dir := testAPI(t)
	saves := filepath.Join(dir, "Saves")
	if err := os.MkdirAll(saves, 0o755); err != nil {
		t.Fatal(err)
	}
	add := func(name string) apiAdded {
		t.Helper()
		var out apiAdded
		exe := file(t, dir, name+`\game.exe`, nil)
		if rerr := rpc(t, a, "addGame", map[string]any{"name": name, "program": exe, "saves": saves}, &out); rerr != nil {
			t.Fatal(rerr)
		}
		if out.Game.ID == 0 || out.Saves == nil {
			t.Fatalf("%s: %+v", name, out)
		}
		return out
	}
	if out := add("NoSyncer"); out.Saves.Added || !strings.Contains(out.Saves.Reason, "isn't installed") {
		t.Errorf("no Syncer: %+v", out.Saves)
	}

	stand(t, &syncerInstalled, func() (string, bool) { return `C:\Syncer.exe`, true })
	var got map[string]any
	unknown := false
	pipe := syncertest.Serve(t, func(method string, params json.RawMessage) (any, int, string) {
		if method != "addFolder" || unknown {
			return nil, -32601, "unknown method"
		}
		_ = json.Unmarshal(params, &got)
		return map[string]any{"id": "x"}, 0, ""
	})
	stand(t, &dialSyncer, func(ctx context.Context) (*syncer.Client, error) { return syncer.DialPipe(ctx, pipe) })
	if out := add("Synced"); !out.Saves.Added || got["label"] != "Synced" || got["path"] != saves || got["sync"] != true {
		t.Errorf("Syncer: %+v, sent %v", out.Saves, got)
	}
	unknown = true
	if out := add("OldSyncer"); out.Saves.Added || !strings.Contains(out.Saves.Reason, "needs an update") {
		t.Errorf("older Syncer: %+v", out.Saves)
	}
	stand(t, &dialSyncer, func(context.Context) (*syncer.Client, error) { return nil, fmt.Errorf("no pipe") })
	if out := add("SyncerOff"); out.Saves.Added || !strings.Contains(out.Saves.Reason, "didn't answer") {
		t.Errorf("Syncer off: %+v", out.Saves)
	}
}

func TestAPISetGame(t *testing.T) {
	a, c, _ := testAPI(t)
	x := scanned(t, c)
	var g library.Game
	rerr := rpc(t, a, "setGame", map[string]any{"id": x.ID, "title": "Ex", "hidden": true, "favorite": true, "collections": []string{"Co-op", " co-op ", "Done"}, "padMode": "xbox"}, &g)
	if rerr != nil || g.CustomTitle != "Ex" || g.SortTitle != "ex" || !g.Hidden || !g.Favorite || len(g.Collections) != 2 || g.PadMode != "xbox" {
		t.Errorf("set %+v %v", g, rerr)
	}
	if rerr := rpc(t, a, "setGame", map[string]any{"id": x.ID, "padMode": "auto", "title": ""}, &g); rerr != nil || g.PadMode != "" || g.CustomTitle != "" || !g.Favorite {
		t.Errorf("reset %+v %v", g, rerr)
	}
	wantCode(t, "bad pad mode", rpc(t, a, "setGame", map[string]any{"id": x.ID, "padMode": "ps"}, nil), rpcInvalidParams)
	wantCode(t, "long title", rpc(t, a, "setGame", map[string]any{"id": x.ID, "title": strings.Repeat("x", 201)}, nil), rpcInvalidParams)
	wantCode(t, "nothing", rpc(t, a, "setGame", map[string]any{"id": x.ID}, nil), rpcInvalidParams)
	wantCode(t, "sortTitle is gone", rpc(t, a, "setGame", map[string]any{"id": x.ID, "sortTitle": "a"}, nil), rpcInvalidParams)
}

func TestAPISetLaunch(t *testing.T) {
	a, c, dir := testAPI(t)
	g := addManual(t, a, dir)
	other := file(t, dir, `Tools\run.bat`, nil)
	var out library.Game
	if rerr := rpc(t, a, "setLaunch", map[string]any{"id": g.ID, "program": other, "quitArgs": "-stop"}, &out); rerr != nil {
		t.Fatal(rerr)
	}
	// No picker, no confirmation; the program becomes the game's key, and
	// arguments not given stay.
	if out.Exe != other || out.Args != "-boot" || out.QuitArgs != "-stop" || out.Key != library.ManualKey(other) {
		t.Errorf("set %+v", out)
	}
	if rerr := rpc(t, a, "setLaunch", map[string]any{"id": g.ID, "args": ""}, &out); rerr != nil || out.Args != "" || out.Exe != other {
		t.Errorf("clear args %+v %v", out, rerr)
	}
	txt := file(t, dir, `Tools\notes.txt`, nil)
	wantCode(t, "relative program", rpc(t, a, "setLaunch", map[string]any{"id": g.ID, "program": `Tools\run.bat`}, nil), rpcInvalidParams)
	wantCode(t, "not a program", rpc(t, a, "setLaunch", map[string]any{"id": g.ID, "program": txt}, nil), rpcFailed)
	wantCode(t, "script args", rpc(t, a, "setLaunch", map[string]any{"id": g.ID, "args": "%PATH%"}, nil), rpcFailed)
	wantCode(t, "two lines", rpc(t, a, "setLaunch", map[string]any{"id": g.ID, "args": "a\nb"}, nil), rpcInvalidParams)
	wantCode(t, "store game", rpc(t, a, "setLaunch", map[string]any{"id": scanned(t, c).ID, "args": "-x"}, nil), rpcFailed)
	a.playing = func() int64 { return g.ID }
	wantCode(t, "while it runs", rpc(t, a, "setLaunch", map[string]any{"id": g.ID, "args": "-y"}, nil), rpcFailed)
	wantCode(t, "reset while it runs", rpc(t, a, "resetLaunch", map[string]any{"id": g.ID}, nil), rpcFailed)
	a.playing = func() int64 { return 0 }
	// A game added by hand has no scan to go back to: it keeps its program.
	if rerr := rpc(t, a, "resetLaunch", map[string]any{"id": g.ID}, &out); rerr != nil || out.Exe != other || out.QuitArgs != "" || !out.UserExe {
		t.Errorf("reset %+v %v", out, rerr)
	}
}

// What the user sets about a game shows over the store's details and
// stays through refreshes and a new match.
func TestAPISetMetaSurvivesRefreshAndMatch(t *testing.T) {
	a, c, _ := testAPI(t)
	x := scanned(t, c)
	if _, err := c.Lib.Update(x.ID, func(g *library.Game) {
		g.Meta = &library.Meta{Description: "store", Genres: []string{"RPG"}, Developers: []string{"Dev"}}
	}); err != nil {
		t.Fatal(err)
	}
	var g library.Game
	if rerr := rpc(t, a, "setMeta", map[string]any{"id": x.ID, "description": "Mine.\nTwo lines.", "genres": []string{"Puzzle", " "}, "releaseDate": "2011-04-19"}, &g); rerr != nil {
		t.Fatal(rerr)
	}
	if m := g.Meta; m.Description != "Mine.\nTwo lines." || m.Genres[0] != "Puzzle" || len(m.Genres) != 1 || m.Developers[0] != "Dev" || m.ReleaseYear != 2011 {
		t.Errorf("shown %+v", m)
	}
	// A refresh writes new store metadata; a new match clears it.
	if _, err := c.Lib.Update(x.ID, func(g *library.Game) { g.Meta = &library.Meta{Description: "fresh"} }); err != nil {
		t.Fatal(err)
	}
	if rerr := rpc(t, a, "setMatch", map[string]any{"id": x.ID, "steamAppId": 620, "name": "Portal 2"}, &g); rerr != nil {
		t.Fatal(rerr)
	}
	if g.SteamAppID != 620 || g.Meta == nil || g.Meta.Description != "Mine.\nTwo lines." || g.User == nil {
		t.Errorf("after match %+v %+v", g.Meta, g.User)
	}
	stored, _ := c.Lib.Get(x.ID)
	if stored.Meta != nil {
		t.Error("the store's metadata wasn't cleared for the new match")
	}
	// Clearing every field drops the user's details.
	if rerr := rpc(t, a, "setMeta", map[string]any{"id": x.ID, "description": "", "genres": []string{}, "releaseDate": ""}, &g); rerr != nil || g.User != nil {
		t.Errorf("cleared %+v %v", g.User, rerr)
	}
	wantCode(t, "bad date", rpc(t, a, "setMeta", map[string]any{"id": x.ID, "releaseDate": "19 April 2011"}, nil), rpcInvalidParams)
	wantCode(t, "nothing", rpc(t, a, "setMeta", map[string]any{"id": x.ID}, nil), rpcInvalidParams)
	wantCode(t, "match without name", rpc(t, a, "setMatch", map[string]any{"id": x.ID, "steamAppId": 620}, nil), rpcInvalidParams)
	wantCode(t, "match without app", rpc(t, a, "setMatch", map[string]any{"id": x.ID, "name": "P"}, nil), rpcInvalidParams)
	if rerr := rpc(t, a, "refreshMetadata", map[string]any{"id": x.ID}, nil); rerr != nil || !c.meta.queued[x.ID] {
		t.Errorf("refresh %v", rerr)
	}
}

func TestAPISetArtFromFile(t *testing.T) {
	a, c, dir := testAPI(t)
	x := scanned(t, c)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 600, 900))); err != nil {
		t.Fatal(err)
	}
	pic := file(t, dir, "cover.png", b.Bytes())
	var g library.Game
	if rerr := rpc(t, a, "setArt", map[string]any{"id": x.ID, "kind": "cover", "file": pic}, &g); rerr != nil {
		t.Fatal(rerr)
	}
	if g.Meta == nil || !strings.HasPrefix(g.Meta.Cover, "/art/") || len(g.Meta.ArtOverrides) != 1 || g.Meta.ArtOverrides[0] != "cover" {
		t.Errorf("art %+v", g.Meta)
	}
	wantCode(t, "bad kind", rpc(t, a, "setArt", map[string]any{"id": x.ID, "kind": "icon", "file": pic}, nil), rpcInvalidParams)
	wantCode(t, "relative file", rpc(t, a, "setArt", map[string]any{"id": x.ID, "kind": "cover", "file": "cover.png"}, nil), rpcInvalidParams)
	wantCode(t, "not a picture", rpc(t, a, "setArt", map[string]any{"id": x.ID, "kind": "cover", "file": file(t, dir, "x.png", []byte("no"))}, nil), rpcFailed)
}

// Playtime corrections count what every PC played under every key the
// game had, and go to the other PCs.
func TestAPIPlaytime(t *testing.T) {
	a, c, dir := testAPI(t)
	x := scanned(t, c)
	tv, err := profile.Open(filepath.Join(dir, "Profile"), "tv", "tv")
	if err != nil {
		t.Fatal(err)
	}
	tv.AddPlaytime("steam:7", "X", 3000)
	keys := profileKeys(&x)
	if len(keys) != 2 || keys[0] != "steam:7" {
		t.Fatalf("keys %v", keys)
	}
	tv.AddPlaytime(keys[1], "X", 600) // by its title, before it was a Steam game
	if err := tv.Flush(); err != nil {
		t.Fatal(err)
	}
	c.profile.store.AddPlaytime("steam:7", "X", 400)
	c.profile.applyAll()
	var pt apiPlaytime
	if rerr := rpc(t, a, "playtime", map[string]any{"id": x.ID}, &pt); rerr != nil || pt.Playtime != 4000 || len(pt.Fixes) != 0 {
		t.Fatalf("playtime %+v %v", pt, rerr)
	}
	if rerr := rpc(t, a, "setPlaytime", map[string]any{"id": x.ID, "seconds": 7200}, &pt); rerr != nil || pt.Playtime != 7200 || len(pt.Fixes) != 1 || pt.Fixes[0].Old != 4000 {
		t.Errorf("set %+v %v", pt, rerr)
	}
	if g, _ := c.Lib.Get(x.ID); g.Playtime != 7200 {
		t.Errorf("library shows %d", g.Playtime)
	}
	if rerr := rpc(t, a, "addPlaytime", map[string]any{"id": x.ID, "seconds": -100000}, &pt); rerr != nil || pt.Playtime != 0 {
		t.Errorf("take away too much %+v %v", pt, rerr)
	}
	if rerr := rpc(t, a, "undoPlaytime", map[string]any{"id": x.ID}, &pt); rerr != nil || pt.Playtime != 7200 {
		t.Errorf("undo %+v %v", pt, rerr)
	}
	if rerr := rpc(t, a, "undoPlaytime", map[string]any{"id": x.ID}, &pt); rerr != nil || pt.Playtime != 4000 {
		t.Errorf("undo again %+v %v", pt, rerr)
	}
	wantCode(t, "nothing to undo", rpc(t, a, "undoPlaytime", map[string]any{"id": x.ID}, nil), rpcFailed)
	wantCode(t, "no seconds", rpc(t, a, "setPlaytime", map[string]any{"id": x.ID}, nil), rpcInvalidParams)
	wantCode(t, "negative set", rpc(t, a, "setPlaytime", map[string]any{"id": x.ID, "seconds": -1}, nil), rpcInvalidParams)
	a.playing = func() int64 { return x.ID }
	wantCode(t, "while it runs", rpc(t, a, "addPlaytime", map[string]any{"id": x.ID, "seconds": 60}, nil), rpcFailed)
	wantCode(t, "undo while it runs", rpc(t, a, "undoPlaytime", map[string]any{"id": x.ID}, nil), rpcFailed)
	a.playing = func() int64 { return 0 }

	// A game with no name to record under can't be corrected.
	exe := file(t, dir, `Sym\game.exe`, nil)
	var added apiAdded
	if rerr := rpc(t, a, "addGame", map[string]any{"name": "™", "program": exe}, &added); rerr != nil {
		t.Fatal(rerr)
	}
	wantCode(t, "no key", rpc(t, a, "setPlaytime", map[string]any{"id": added.Game.ID, "seconds": 60}, nil), rpcFailed)

	var list []apiPlayed
	if rerr := rpc(t, a, "exportPlaytime", nil, &list); rerr != nil || len(list) != 2 {
		t.Fatalf("export %+v %v", list, rerr)
	}
	var text string
	if rerr := rpc(t, a, "exportPlaytime", map[string]any{"csv": true}, &text); rerr != nil || !strings.HasPrefix(text, "id,title,playtime,storePlaytime,lastPlayed\n") || !strings.Contains(text, fmt.Sprintf("%d,X,4000,", x.ID)) {
		t.Errorf("csv %q %v", text, rerr)
	}
}

func TestAPIPlayBadParams(t *testing.T) {
	a, _, _ := testAPI(t)
	wantCode(t, "no id", rpc(t, a, "play", nil, nil), rpcInvalidParams)
	wantCode(t, "no game", rpc(t, a, "play", map[string]any{"id": 42}, nil), rpcFailed)
}

// Over the pipe: one JSON-RPC message per line, answers carry the id,
// notifications get none, and the switch in Settings closes it.
func TestControlPipe(t *testing.T) {
	a, c, _ := testAPI(t)
	a.name, a.off = fmt.Sprintf(`\\.\pipe\seaglass-test-%d`, time.Now().UnixNano()), false
	a.set(true)
	t.Cleanup(func() { a.set(false) })
	conn, err := winio.DialPipe(a.name, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	ask := func(line string) map[string]any {
		t.Helper()
		if _, err := conn.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		b, err := r.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	code := func(m map[string]any) float64 {
		e, _ := m["error"].(map[string]any)
		c, _ := e["code"].(float64)
		return c
	}
	if m := ask(`{"jsonrpc":"2.0","id":7,"method":"status"}`); m["id"] != 7.0 || m["result"].(map[string]any)["protocol"] != 1.0 {
		t.Errorf("status %v", m)
	}
	if m := ask(`{not json`); code(m) != rpcParseError {
		t.Errorf("parse error %v", m)
	}
	if m := ask(`{"id":1,"method":"status"}`); code(m) != rpcInvalidRequest {
		t.Errorf("not 2.0 %v", m)
	}
	// A notification first: the next answer is the call's.
	if m := ask(`{"jsonrpc":"2.0","method":"rescan"}` + "\n" + `{"jsonrpc":"2.0","id":"b","method":"nope"}`); m["id"] != "b" || code(m) != rpcMethodNotFound {
		t.Errorf("after a notification %v", m)
	}
	v := c.Settings.Get()
	v.NoControlAPI = true
	if _, err := c.Settings.Set(v); err != nil {
		t.Fatal(err)
	}
	if m := ask(`{"jsonrpc":"2.0","id":2,"method":"status"}`); code(m) != rpcFailed {
		t.Errorf("switched off, open connection: %v", m)
	}
	a.set(false)
	if c, err := winio.DialPipe(a.name, ptr(time.Second)); err == nil {
		c.Close()
		t.Error("the pipe is still open")
	}
}

func ptr[T any](v T) *T { return &v }
