package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Microsoft/go-winio"

	"github.com/ApolloF/Seaglass/internal/library"
	"github.com/ApolloF/Seaglass/internal/logx"
	"github.com/ApolloF/Seaglass/internal/meta"
	"github.com/ApolloF/Seaglass/internal/platform"
	"github.com/ApolloF/Seaglass/internal/profile"
	"github.com/ApolloF/Seaglass/internal/scan"
	"github.com/ApolloF/Seaglass/internal/syncer"
)

// ControlPipe is where scripts and other programs (seaglass-cli) control
// Seaglass: JSON-RPC 2.0, one message per line, for this Windows user
// only (docs/api.md). Any program running as the user can use it; the
// switch in Settings closes it.
const ControlPipe = `\\.\pipe\seaglass`

const (
	apiProtocol = 1
	apiMaxLine  = 1 << 20 // bytes per request
)

// JSON-RPC error codes.
const (
	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
	rpcFailed         = -32000 // the call was valid but didn't work (message says why)
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func badParams(format string, a ...any) *rpcError {
	return &rpcError{rpcInvalidParams, fmt.Sprintf(format, a...)}
}

func failed(err error) *rpcError { return &rpcError{rpcFailed, err.Error()} }

// controlAPI serves ControlPipe while the switch in Settings is on.
type controlAPI struct {
	c    *Core
	name string
	off  bool // dev builds never serve it
	// playing is the game running now (0: none); tests stand in for it.
	playing func() int64

	mu sync.Mutex
	ln net.Listener
}

func newControlAPI(c *Core, name string, off bool) *controlAPI {
	return &controlAPI{c: c, name: name, off: off, playing: func() int64 {
		if cur := c.Launch.Current(); !cur.Phase.Done() {
			return cur.GameID
		}
		return 0
	}}
}

// set opens or closes the pipe.
func (a *controlAPI) set(on bool) {
	if a == nil || a.off {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case on && a.ln == nil:
		ln, err := listenControl(a.name)
		if err != nil {
			logx.Printf("control pipe: %v", err)
			return
		}
		a.ln = ln
		go a.serve(ln)
	case !on && a.ln != nil:
		_ = a.ln.Close()
		a.ln = nil
	}
}

// listenControl opens the pipe for this Windows user alone (not even
// administrators), like the dev pipe.
func listenControl(name string) (net.Listener, error) {
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(name, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;" + sid + ")",
		InputBufferSize:    64 << 10,
		OutputBufferSize:   64 << 10,
	})
}

func (a *controlAPI) serve(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go a.handle(conn)
	}
}

type apiConn struct {
	c  net.Conn
	mu sync.Mutex
}

func (ac *apiConn) send(m rpcMessage) {
	m.JSONRPC = "2.0"
	b, err := json.Marshal(m)
	if err != nil {
		b, _ = json.Marshal(rpcMessage{JSONRPC: "2.0", ID: m.ID, Error: &rpcError{rpcFailed, "the answer couldn't be encoded"}})
	}
	ac.mu.Lock()
	defer ac.mu.Unlock()
	_ = ac.c.SetWriteDeadline(time.Now().Add(30 * time.Second))
	_, _ = ac.c.Write(append(b, '\n'))
}

func (a *controlAPI) handle(conn net.Conn) {
	ac := &apiConn{c: conn}
	ctx, cancel := context.WithCancel(a.c.ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		wg.Wait()
		conn.Close()
	}()
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64<<10), apiMaxLine)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			ac.send(rpcMessage{ID: json.RawMessage("null"), Error: &rpcError{rpcParseError, "not valid JSON"}})
			continue
		}
		if req.JSONRPC != "2.0" || req.Method == "" {
			ac.send(rpcMessage{ID: idOrNull(req.ID), Error: &rpcError{rpcInvalidRequest, "not a JSON-RPC 2.0 request"}})
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			var res any
			var rerr *rpcError
			if a.c.Settings.Get().NoControlAPI {
				// Switched off while this connection was open.
				rerr = &rpcError{rpcFailed, "control by scripts is off in Seaglass settings"}
			} else {
				res, rerr = a.call(ctx, req.Method, req.Params)
			}
			if len(req.ID) == 0 {
				return // a notification: no answer
			}
			if rerr != nil {
				ac.send(rpcMessage{ID: req.ID, Error: rerr})
			} else {
				ac.send(rpcMessage{ID: req.ID, Result: res})
			}
		}()
	}
}

func idOrNull(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return json.RawMessage("null")
	}
	return id
}

// params decodes a method's params, refusing fields it doesn't have (a
// misspelt option would otherwise do nothing).
func params[T any](raw json.RawMessage) (T, *rpcError) {
	var v T
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&v); err != nil {
		return v, badParams("bad params: %v", err)
	}
	return v, nil
}

type idParams struct {
	ID int64 `json:"id"`
}

// apiStatus is what status reports.
type apiStatus struct {
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
	Playing  int64  `json:"playing,omitempty"` // the game running now
}

// apiAdded is what addGame reports: the game, and whether Syncer took its
// save folder (only when one was given).
type apiAdded struct {
	Game  library.Game `json:"game"`
	Saves *savesResult `json:"saves,omitempty"`
}

type savesResult struct {
	Added  bool   `json:"added"`
	Reason string `json:"reason,omitempty"`
}

// apiPlaytime is a game's playtime and the corrections this PC made.
type apiPlaytime struct {
	Playtime      int64         `json:"playtime"`
	StorePlaytime int64         `json:"storePlaytime"`
	LastPlayed    int64         `json:"lastPlayed"`
	Fixes         []profile.Fix `json:"fixes"`
}

// apiPlayed is one game's line in exportPlaytime.
type apiPlayed struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	Playtime      int64  `json:"playtime"`
	StorePlaytime int64  `json:"storePlaytime"`
	LastPlayed    int64  `json:"lastPlayed"`
}

func (a *controlAPI) call(ctx context.Context, method string, raw json.RawMessage) (any, *rpcError) {
	switch method {
	case "status":
		return apiStatus{Protocol: apiProtocol, Version: a.c.Version, Playing: a.playing()}, nil
	case "games":
		return a.c.games(), nil
	case "game":
		g, rerr := a.game(raw)
		return g.WithUser(), rerr
	case "addGame":
		return a.addGame(raw)
	case "removeGame":
		return a.removeGame(raw)
	case "setGame":
		return a.setGame(raw)
	case "setLaunch":
		return a.setLaunch(raw)
	case "resetLaunch":
		return a.resetLaunch(raw)
	case "setMeta":
		return a.setMeta(raw)
	case "setArt":
		return a.setArt(raw)
	case "setMatch":
		return a.setMatch(raw)
	case "refreshMetadata":
		g, rerr := a.game(raw)
		if rerr != nil {
			return nil, rerr
		}
		logx.Printf("api: refreshMetadata %d", g.ID)
		if err := a.lib().RefreshMetadata(g.ID); err != nil {
			return nil, failed(err)
		}
		return true, nil
	case "playtime":
		g, rerr := a.game(raw)
		if rerr != nil {
			return nil, rerr
		}
		return a.c.playtimeOf(g), nil
	case "setPlaytime", "addPlaytime":
		return a.correctPlaytime(method, raw)
	case "undoPlaytime":
		g, rerr := a.game(raw)
		if rerr != nil {
			return nil, rerr
		}
		return a.fixPlaytime(g, "undoPlaytime", func(st *profile.Store, keys []string, _ string) (profile.Fix, error) {
			return st.UndoFix(keys)
		})
	case "exportPlaytime":
		p, rerr := params[struct {
			CSV bool `json:"csv"`
		}](raw)
		if rerr != nil {
			return nil, rerr
		}
		return a.exportPlaytime(p.CSV)
	case "play":
		g, rerr := a.game(raw)
		if rerr != nil {
			return nil, rerr
		}
		logx.Printf("api: play %d", g.ID)
		if err := NewLaunchService(a.c).play(g.ID, ""); err != nil {
			return nil, failed(err)
		}
		return true, nil
	case "rescan":
		logx.Printf("api: rescan")
		a.c.RequestScan()
		return true, nil
	case "cli":
		return a.cli(ctx, raw)
	}
	return nil, &rpcError{rpcMethodNotFound, "unknown method " + strconv.Quote(method)}
}

func (a *controlAPI) lib() *LibraryService { return NewLibraryService(a.c) }

// game is the game params name by id.
func (a *controlAPI) game(raw json.RawMessage) (library.Game, *rpcError) {
	p, rerr := params[idParams](raw)
	if rerr != nil {
		return library.Game{}, rerr
	}
	return a.gameByID(p.ID)
}

func (a *controlAPI) gameByID(id int64) (library.Game, *rpcError) {
	if id <= 0 {
		return library.Game{}, badParams("id is required")
	}
	g, ok := a.c.Lib.Get(id)
	if !ok {
		return g, failed(fmt.Errorf("no game has id %d", id))
	}
	return g, nil
}

// notRunning refuses changes to the game that's running.
func (a *controlAPI) notRunning(g library.Game) *rpcError {
	if g.ID != 0 && a.playing() == g.ID {
		return failed(errors.New(g.DisplayTitle() + " is running"))
	}
	return nil
}

// absPath checks a path given to a method: absolute, so it doesn't depend
// on Seaglass's own working folder ("" when optional and not given).
func absPath(name, p string, required bool) (string, *rpcError) {
	p = strings.TrimSpace(p)
	switch {
	case p == "" && required:
		return "", badParams("%s is required", name)
	case p == "":
		return "", nil
	case !filepath.IsAbs(p):
		return "", badParams("%s must be an absolute path", name)
	}
	return filepath.Clean(p), nil
}

// errProgramFile is the refusal of a program the control pipe names.
var errProgramFile = errors.New("the program must be an existing .exe, .cmd or .bat file")

func (a *controlAPI) addGame(raw json.RawMessage) (any, *rpcError) {
	p, rerr := params[struct {
		Name     string `json:"name"`
		Program  string `json:"program"`
		Args     string `json:"args"`
		Folder   string `json:"folder"`
		QuitArgs string `json:"quitArgs"`
		Saves    string `json:"saves"`
	}](raw)
	if rerr != nil {
		return nil, rerr
	}
	name, err := cleanTitle(p.Name)
	if err != nil {
		return nil, badParams("name: %v", err)
	}
	if name == "" {
		return nil, badParams("name is required")
	}
	program, rerr := absPath("program", p.Program, true)
	if rerr != nil {
		return nil, rerr
	}
	folder, rerr := absPath("folder", p.Folder, false)
	if rerr != nil {
		return nil, rerr
	}
	saves, rerr := absPath("saves", p.Saves, false)
	if rerr != nil {
		return nil, rerr
	}
	if err := checkArgs(p.Args, p.QuitArgs); err != nil {
		return nil, badParams("%v", err)
	}
	args, quitArgs := strings.TrimSpace(p.Args), strings.TrimSpace(p.QuitArgs)
	switch {
	case !isProgram(program):
		return nil, failed(errProgramFile)
	case folder != "" && !platform.IsDir(folder):
		return nil, failed(errors.New("the folder doesn't exist"))
	case saves != "" && !platform.IsDir(saves):
		return nil, failed(errors.New("the save folder doesn't exist"))
	}
	if platform.IsScript(program) {
		for _, x := range []string{args, quitArgs} {
			if err := platform.CheckScriptArgs(x); err != nil {
				return nil, failed(err)
			}
		}
	}
	dir := cmpOr(folder, filepath.Dir(program))
	if quitArgs != "" && !quitsWithArgs(library.Game{Exe: program, Dir: dir, QuitArgs: quitArgs}) {
		return nil, failed(errors.New("quit arguments only work with a launcher or script outside the game's folder: the game's own program would start it a second time"))
	}
	g, err := a.c.Lib.AddManual(library.Found{Title: name, SortTitle: scan.SortTitle(name), Exe: program, Dir: folder, Args: args}, quitArgs, time.Now())
	if err != nil {
		return nil, failed(err)
	}
	logx.Printf("api: addGame %d %q %s", g.ID, name, platform.CommandLine(program, args))
	a.c.emit(EventLibraryChanged, "api")
	a.c.meta.queueNow(g.ID)
	out := apiAdded{Game: g.WithUser()}
	if saves != "" {
		r := a.c.addSaves(name, saves)
		logx.Printf("api: addGame %d saves %s: added %v %s", g.ID, saves, r.Added, r.Reason)
		out.Saves = &r
	}
	return out, nil
}

// dialSyncer connects to Syncer for the control pipe, starting it when it
// isn't running; tests stand in for it.
var dialSyncer = func(ctx context.Context) (*syncer.Client, error) { return syncer.Dial(ctx, true) }

// addSaves has Syncer sync and back up a game's save folder. The game is
// in the library whatever happens: the reason says what didn't.
func (c *Core) addSaves(title, path string) savesResult {
	if _, ok := syncerInstalled(); !ok {
		return savesResult{Reason: "Syncer isn't installed"}
	}
	ctx, cancel := context.WithTimeout(c.ctx, 2*time.Minute)
	defer cancel()
	cl, err := dialSyncer(ctx)
	switch {
	case errors.Is(err, syncer.ErrOutdated):
		return savesResult{Reason: err.Error()}
	case err != nil:
		return savesResult{Reason: "Syncer didn't answer (it may be off for other apps in its settings)"}
	}
	defer cl.Close()
	err = cl.AddFolder(ctx, title, path)
	switch {
	case err == nil:
		return savesResult{Added: true}
	case syncer.UnknownMethod(err):
		return savesResult{Reason: "Syncer needs an update to add save folders"}
	case ctx.Err() != nil:
		return savesResult{Reason: "Syncer is still adding the folder"}
	}
	return savesResult{Reason: strings.TrimPrefix(err.Error(), "Syncer: ")}
}

func (a *controlAPI) removeGame(raw json.RawMessage) (any, *rpcError) {
	g, rerr := a.game(raw)
	if rerr != nil {
		return nil, rerr
	}
	if rerr := a.notRunning(g); rerr != nil {
		return nil, rerr
	}
	if _, err := a.c.Lib.RemoveManual(g.ID); err != nil {
		return nil, failed(err)
	}
	logx.Printf("api: removeGame %d %q", g.ID, g.DisplayTitle())
	a.c.emit(EventLibraryChanged, "api")
	return g.WithUser(), nil
}

func (a *controlAPI) setGame(raw json.RawMessage) (any, *rpcError) {
	p, rerr := params[struct {
		ID          int64     `json:"id"`
		Title       *string   `json:"title"`
		Hidden      *bool     `json:"hidden"`
		Favorite    *bool     `json:"favorite"`
		Collections *[]string `json:"collections"`
		PadMode     *string   `json:"padMode"`
	}](raw)
	if rerr != nil {
		return nil, rerr
	}
	if _, rerr := a.gameByID(p.ID); rerr != nil {
		return nil, rerr
	}
	var what []string
	var title, mode string
	if p.Title != nil {
		t, err := cleanTitle(*p.Title)
		if err != nil {
			return nil, badParams("title: %v", err)
		}
		title = t
		what = append(what, "title "+strconv.Quote(t))
	}
	if p.PadMode != nil {
		m, err := padModeOf(*p.PadMode)
		if err != nil {
			return nil, badParams("padMode: %v", err)
		}
		mode = m
		what = append(what, "padMode "+cmpOr(m, "auto"))
	}
	var cols []string
	if p.Collections != nil {
		cols = library.CleanCollections(*p.Collections)
		what = append(what, "collections "+strings.Join(cols, ","))
	}
	if p.Hidden != nil {
		what = append(what, "hidden "+strconv.FormatBool(*p.Hidden))
	}
	if p.Favorite != nil {
		what = append(what, "favorite "+strconv.FormatBool(*p.Favorite))
	}
	if len(what) == 0 {
		return nil, badParams("nothing to set")
	}
	g, err := a.lib().update(p.ID, func(g *library.Game) {
		if p.Title != nil {
			setTitle(g, title)
		}
		if p.PadMode != nil {
			g.PadMode = mode
		}
		if p.Collections != nil {
			g.Collections = cols
		}
		if p.Hidden != nil {
			g.Hidden = *p.Hidden
		}
		if p.Favorite != nil {
			g.Favorite = *p.Favorite
		}
	})
	if err != nil {
		return nil, failed(err)
	}
	logx.Printf("api: setGame %d %s", p.ID, strings.Join(what, ", "))
	return g, nil
}

func (a *controlAPI) setLaunch(raw json.RawMessage) (any, *rpcError) {
	p, rerr := params[struct {
		ID       int64   `json:"id"`
		Program  *string `json:"program"`
		Args     *string `json:"args"`
		QuitArgs *string `json:"quitArgs"`
	}](raw)
	if rerr != nil {
		return nil, rerr
	}
	g, rerr := a.gameByID(p.ID)
	if rerr != nil {
		return nil, rerr
	}
	if rerr := a.notRunning(g); rerr != nil {
		return nil, rerr
	}
	program, args, quitArgs := "", g.Args, g.QuitArgs
	if p.Program != nil {
		if program, rerr = absPath("program", *p.Program, false); rerr != nil {
			return nil, rerr
		}
	}
	if p.Args != nil {
		args = *p.Args
	}
	if p.QuitArgs != nil {
		quitArgs = *p.QuitArgs
	}
	if err := checkArgs(args, quitArgs); err != nil {
		return nil, badParams("%v", err)
	}
	// No picker and no Yes/No dialog: the person chose to let scripts
	// control Seaglass (and the log says what changed).
	ch, err := checkLaunch(g, program, args, quitArgs, func(exe string) error {
		if !isProgram(exe) {
			return errProgramFile
		}
		return nil
	})
	if err != nil {
		return nil, failed(err)
	}
	if ch.unchanged {
		return g.WithUser(), nil
	}
	saved, err := a.lib().applyLaunch(ch)
	if err != nil {
		return nil, failed(err)
	}
	msg := fmt.Sprintf("api: setLaunch %d %s", g.ID, platform.CommandLine(ch.exe, ch.args))
	if ch.quitArgs != "" {
		msg += ", quit: " + ch.quitArgs
	}
	logx.Printf("%s", msg)
	return saved, nil
}

func (a *controlAPI) resetLaunch(raw json.RawMessage) (any, *rpcError) {
	g, rerr := a.game(raw)
	if rerr != nil {
		return nil, rerr
	}
	if rerr := a.notRunning(g); rerr != nil {
		return nil, rerr
	}
	saved, err := a.lib().ResetLaunch(g.ID)
	if err != nil {
		return nil, failed(err)
	}
	logx.Printf("api: resetLaunch %d", g.ID)
	return saved, nil
}

// Limits on the details the user sets.
const (
	maxDescription = 10000
	maxListItem    = 100
	maxListItems   = 20
)

func (a *controlAPI) setMeta(raw json.RawMessage) (any, *rpcError) {
	p, rerr := params[struct {
		ID          int64     `json:"id"`
		Description *string   `json:"description"`
		Developers  *[]string `json:"developers"`
		Publishers  *[]string `json:"publishers"`
		Genres      *[]string `json:"genres"`
		ReleaseDate *string   `json:"releaseDate"`
	}](raw)
	if rerr != nil {
		return nil, rerr
	}
	if _, rerr := a.gameByID(p.ID); rerr != nil {
		return nil, rerr
	}
	var what []string
	var desc, date string
	if p.Description != nil {
		desc = strings.TrimSpace(*p.Description)
		if len(desc) > maxDescription || !plainLines(desc) {
			return nil, badParams("description must be plain text, at most %d characters", maxDescription)
		}
		what = append(what, "description")
	}
	lists := map[string][]string{}
	for name, l := range map[string]*[]string{"developers": p.Developers, "publishers": p.Publishers, "genres": p.Genres} {
		if l == nil {
			continue
		}
		clean, err := cleanList(*l)
		if err != nil {
			return nil, badParams("%s: %v", name, err)
		}
		lists[name] = clean
		what = append(what, name)
	}
	if p.ReleaseDate != nil {
		date = strings.TrimSpace(*p.ReleaseDate)
		if _, err := time.Parse(time.DateOnly, date); date != "" && err != nil {
			return nil, badParams("releaseDate must be YYYY-MM-DD")
		}
		what = append(what, "releaseDate "+cmpOr(date, `""`))
	}
	if len(what) == 0 {
		return nil, badParams("nothing to set")
	}
	g, err := a.lib().update(p.ID, func(g *library.Game) {
		u := library.UserMeta{}
		if g.User != nil {
			u = *g.User
		}
		if p.Description != nil {
			u.Description = desc
		}
		if l, ok := lists["developers"]; ok {
			u.Developers = l
		}
		if l, ok := lists["publishers"]; ok {
			u.Publishers = l
		}
		if l, ok := lists["genres"]; ok {
			u.Genres = l
		}
		if p.ReleaseDate != nil {
			u.ReleaseDate = date
		}
		g.User = &u
		if u.Empty() {
			g.User = nil
		}
	})
	if err != nil {
		return nil, failed(err)
	}
	logx.Printf("api: setMeta %d %s", p.ID, strings.Join(what, ", "))
	return g, nil
}

// plainLines reports whether s is text without control characters other
// than line breaks and tabs.
func plainLines(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r != '\n' && r != '\t' && r != '\r' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return false
		}
	}
	return true
}

// cleanList tidies a list of names (developers, genres): trimmed, empty
// ones dropped.
func cleanList(l []string) ([]string, error) {
	var out []string
	for _, s := range l {
		s = strings.TrimSpace(s)
		switch {
		case s == "":
			continue
		case utf8.RuneCountInString(s) > maxListItem || !plainText(s):
			return nil, fmt.Errorf("each name must be one line of plain text, at most %d characters", maxListItem)
		}
		out = append(out, s)
	}
	if len(out) > maxListItems {
		return nil, fmt.Errorf("at most %d names", maxListItems)
	}
	return out, nil
}

// artDir is where art is stored; tests stand in for it.
var artDir = func() string { return platform.CacheDir("art") }

func (a *controlAPI) setArt(raw json.RawMessage) (any, *rpcError) {
	p, rerr := params[struct {
		ID   int64  `json:"id"`
		Kind string `json:"kind"`
		File string `json:"file"`
	}](raw)
	if rerr != nil {
		return nil, rerr
	}
	if _, ok := artKinds[p.Kind]; !ok {
		return nil, badParams("kind must be cover, backdrop, hero or logo")
	}
	file, rerr := absPath("file", p.File, true)
	if rerr != nil {
		return nil, rerr
	}
	if _, rerr := a.gameByID(p.ID); rerr != nil {
		return nil, rerr
	}
	fi, err := os.Stat(file)
	switch {
	case err != nil || !fi.Mode().IsRegular():
		return nil, failed(errors.New("the picture file doesn't exist"))
	case fi.Size() > meta.MaxArtFile:
		return nil, failed(errors.New("the picture is larger than 20 MB"))
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, failed(err)
	}
	art, err := meta.StoreArt(artDir(), b, artKinds[p.Kind])
	if err != nil {
		return nil, failed(err)
	}
	g, err := a.lib().SetArt(p.ID, p.Kind, art)
	if err != nil {
		return nil, failed(err)
	}
	logx.Printf("api: setArt %d %s %s", p.ID, p.Kind, file)
	return g, nil
}

func (a *controlAPI) setMatch(raw json.RawMessage) (any, *rpcError) {
	p, rerr := params[struct {
		ID         int64  `json:"id"`
		SteamAppID int    `json:"steamAppId"`
		Name       string `json:"name"`
	}](raw)
	if rerr != nil {
		return nil, rerr
	}
	name := strings.TrimSpace(p.Name)
	switch {
	case p.SteamAppID <= 0:
		return nil, badParams("steamAppId must be a Steam app id")
	case name == "" || len(name) > 200 || !plainText(name):
		return nil, badParams("name must be the game's name, at most 200 characters")
	}
	if _, rerr := a.gameByID(p.ID); rerr != nil {
		return nil, rerr
	}
	g, err := a.lib().SetMatch(p.ID, p.SteamAppID, name)
	if err != nil {
		return nil, failed(err)
	}
	logx.Printf("api: setMatch %d steam %d %q", p.ID, p.SteamAppID, name)
	return g, nil
}

func (a *controlAPI) correctPlaytime(method string, raw json.RawMessage) (any, *rpcError) {
	p, rerr := params[struct {
		ID      int64  `json:"id"`
		Seconds *int64 `json:"seconds"`
	}](raw)
	if rerr != nil {
		return nil, rerr
	}
	switch {
	case p.Seconds == nil:
		return nil, badParams("seconds is required")
	case method == "setPlaytime" && (*p.Seconds < 0 || *p.Seconds > profile.MaxPlaytime):
		return nil, badParams("seconds must be between 0 and %d", int64(profile.MaxPlaytime))
	case *p.Seconds < -profile.MaxPlaytime || *p.Seconds > profile.MaxPlaytime:
		return nil, badParams("seconds must be between -%d and %d", int64(profile.MaxPlaytime), int64(profile.MaxPlaytime))
	}
	g, rerr := a.gameByID(p.ID)
	if rerr != nil {
		return nil, rerr
	}
	secs := *p.Seconds
	return a.fixPlaytime(g, method, func(st *profile.Store, keys []string, title string) (profile.Fix, error) {
		if method == "setPlaytime" {
			return st.SetTotal(keys, title, secs)
		}
		return st.AddTotal(keys, title, secs)
	})
}

func (a *controlAPI) fixPlaytime(g library.Game, method string, fix func(st *profile.Store, keys []string, title string) (profile.Fix, error)) (any, *rpcError) {
	if rerr := a.notRunning(g); rerr != nil {
		return nil, rerr
	}
	f, err := a.c.correctPlaytime(g, fix)
	if err != nil {
		return nil, failed(err)
	}
	logx.Printf("api: %s %d %d → %d seconds", method, g.ID, f.Old, f.New)
	g, _ = a.c.Lib.Get(g.ID)
	return a.c.playtimeOf(g), nil
}

// correctPlaytime changes a game's total playtime for the person playing
// (see profile.Store.SetTotal). Only playtime recorded in the profile can
// be corrected: anything else would be undone by the next recompute.
func (c *Core) correctPlaytime(g library.Game, fix func(st *profile.Store, keys []string, title string) (profile.Fix, error)) (profile.Fix, error) {
	p := c.profile
	switch {
	case p == nil || p.store == nil:
		return profile.Fix{}, errors.New("playtime can't be corrected: the profile folder couldn't be opened")
	case !p.store.Healthy():
		return profile.Fix{}, errors.New("playtime can't be corrected: this PC's profile file can't be read")
	}
	keys := profileKeys(&g)
	if len(keys) == 0 {
		return profile.Fix{}, errors.New(g.DisplayTitle() + " has no name to record its playtime under")
	}
	f, err := fix(p.store, keys, g.DisplayTitle())
	if err != nil {
		return f, err
	}
	p.applyAll()
	return f, nil
}

// playtimeOf is a game's playtime, with the corrections this PC made.
func (c *Core) playtimeOf(g library.Game) apiPlaytime {
	out := apiPlaytime{Playtime: g.Playtime, StorePlaytime: g.StorePlaytime, LastPlayed: g.LastPlayed, Fixes: []profile.Fix{}}
	if p := c.profile; p != nil && p.store != nil {
		out.Fixes = p.store.Fixes(profileKeys(&g))
	}
	return out
}

func (a *controlAPI) exportPlaytime(asCSV bool) (any, *rpcError) {
	games := a.c.Lib.Games()
	list := make([]apiPlayed, 0, len(games))
	for _, g := range games {
		list = append(list, apiPlayed{ID: g.ID, Title: g.DisplayTitle(), Playtime: g.Playtime, StorePlaytime: g.StorePlaytime, LastPlayed: g.LastPlayed})
	}
	if !asCSV {
		return list, nil
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"id", "title", "playtime", "storePlaytime", "lastPlayed"})
	for _, g := range list {
		_ = w.Write([]string{strconv.FormatInt(g.ID, 10), g.Title, strconv.FormatInt(g.Playtime, 10), strconv.FormatInt(g.StorePlaytime, 10), strconv.FormatInt(g.LastPlayed, 10)})
	}
	w.Flush()
	return b.String(), nil
}
