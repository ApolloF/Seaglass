package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ApolloF/Seaglass/internal/library"
)

// Every command seaglass-cli knows turns into its method, with games found
// by id or title and paths taken against the terminal's folder.
func TestCLICommands(t *testing.T) {
	a, c, _ := testAPI(t)
	x := scanned(t, c)
	now := time.Now()
	_, err := c.Lib.AddManual(library.Found{Title: "Portal Tool", SortTitle: "portal tool", Exe: `D:\Tools\portal.exe`}, "", now)
	if err != nil {
		t.Fatal(err)
	}
	id := func(g library.Game) string { return fmt.Sprint(g.ID) }
	cwd := `D:\Work`
	for _, tc := range []struct {
		args   string
		method string
		params string
	}{
		{"status", "status", `{}`},
		{"games", "games", `{}`},
		{"rescan", "rescan", `{}`},
		{"game show x", "game", `{"id":1}`},
		{"game show " + id(x), "game", `{"id":1}`},
		{"game show PORTAL|TOOL", "game", `{"id":2}`},
		{"game add --name Hades --program bin\\hades.exe --args -windowed --folder=. --quit-args -q --saves C:\\Saves", "addGame",
			`{"args":"-windowed","folder":"D:\\Work","name":"Hades","program":"D:\\Work\\bin\\hades.exe","quitArgs":"-q","saves":"C:\\Saves"}`},
		{"game remove 2", "removeGame", `{"id":2}`},
		{"game set x --title Ex --hidden on --favorite off --collections Co-op,|Done --pad-mode xbox", "setGame",
			`{"collections":["Co-op","Done"],"favorite":false,"hidden":true,"id":1,"padMode":"xbox","title":"Ex"}`},
		{"game set x --collections=", "setGame", `{"collections":[],"id":1}`},
		{"game launch 2 --program ..\\run.cmd --args --fast", "setLaunch", `{"args":"--fast","id":2,"program":"D:\\run.cmd"}`},
		{"game launch 2 --reset", "resetLaunch", `{"id":2}`},
		{"game meta x --description Good --developers A,B --publishers P --genres RPG --release-date 2020-01-02", "setMeta",
			`{"description":"Good","developers":["A","B"],"genres":["RPG"],"id":1,"publishers":["P"],"releaseDate":"2020-01-02"}`},
		{"game art x cover pics\\c.png", "setArt", `{"file":"D:\\Work\\pics\\c.png","id":1,"kind":"cover"}`},
		{"game match x 620", "setMatch", `{"id":1,"name":"X","steamAppId":620}`},
		{"game match x 620 --name Portal|2", "setMatch", `{"id":1,"name":"Portal 2","steamAppId":620}`},
		{"game refresh x", "refreshMetadata", `{"id":1}`},
		{"playtime x", "playtime", `{"id":1}`},
		{"playtime set x 12h30m", "setPlaytime", `{"id":1,"seconds":45000}`},
		{"playtime set x 3600", "setPlaytime", `{"id":1,"seconds":3600}`},
		{"playtime add x -90m", "addPlaytime", `{"id":1,"seconds":-5400}`},
		{"playtime add x +2h", "addPlaytime", `{"id":1,"seconds":7200}`},
		{"playtime undo x", "undoPlaytime", `{"id":1}`},
		{"playtime export", "exportPlaytime", `{"csv":false}`},
		{"playtime export --csv", "exportPlaytime", `{"csv":true}`},
		{"play Portal|Tool", "play", `{"id":2}`},
	} {
		// "|" stands for a space inside one argument.
		args := strings.Fields(tc.args)
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "|", " ")
		}
		call, rerr := a.parseCLI(args, cwd)
		if rerr != nil {
			t.Errorf("%s: %v", tc.args, rerr.Message)
			continue
		}
		got, _ := json.Marshal(call.params)
		if call.method != tc.method || string(got) != tc.params {
			t.Errorf("%s:\n got %s %s\nwant %s %s", tc.args, call.method, got, tc.method, tc.params)
		}
	}
	if call, rerr := a.parseCLI([]string{"help"}, cwd); rerr != nil || !call.help {
		t.Error("help")
	}
}

func TestCLIUsageErrors(t *testing.T) {
	a, c, _ := testAPI(t)
	now := time.Now()
	for i, title := range []string{"Twin", "twin"} {
		if _, err := c.Lib.AddManual(library.Found{Title: title, Exe: fmt.Sprintf(`D:\Twin%d\twin.exe`, i)}, "", now); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args []string
		cwd  string
		want string
	}{
		{nil, "", "no command"},
		{[]string{"dance"}, "", "unknown command"},
		{[]string{"games", "now"}, "", "takes no arguments"},
		{[]string{"game"}, "", "game what"},
		{[]string{"game", "fly", "x"}, "", "unknown command"},
		{[]string{"game", "show"}, "", "which game"},
		{[]string{"game", "show", "Nothing"}, "", "no game is called"},
		{[]string{"game", "show", "tw"}, "", "did you mean"},
		{[]string{"game", "show", "TWIN"}, "", "use the id"},
		{[]string{"game", "add", "--name", "A"}, "", "--program is required"},
		{[]string{"game", "add", "--name", "A", "--program", "a.exe"}, "", "current folder isn't known"},
		{[]string{"game", "add", "--name"}, "", "needs a value"},
		{[]string{"game", "add", "--nme", "A"}, "", "unknown option --nme"},
		{[]string{"game", "set", "x"}, "", "nothing to set"},
		{[]string{"game", "set", "x", "--hidden", "maybe"}, "", "on or off"},
		{[]string{"game", "set", "x", "--sort-title", "a"}, "", "unknown option"},
		{[]string{"game", "launch", "x", "--reset", "--args", "a"}, "", "on its own"},
		{[]string{"game", "launch", "x", "--reset=yes"}, "", "takes no value"},
		{[]string{"game", "art", "x", "icon", `C:\a.png`}, "", "cover, backdrop, hero or logo"},
		{[]string{"game", "match", "x", "portal"}, "", "isn't a Steam app id"},
		{[]string{"playtime"}, "", "which game"},
		{[]string{"playtime", "set", "x", "-1h"}, "", "isn't a duration"},
		{[]string{"playtime", "set", "x", "soon"}, "", "isn't a duration"},
		{[]string{"playtime", "add", "x"}, "", "playtime add"},
		{[]string{"playtime", "export", "now"}, "", "unexpected"},
	} {
		_, rerr := a.parseCLI(tc.args, tc.cwd)
		if rerr == nil || rerr.Code != rpcInvalidParams || !strings.Contains(rerr.Message, tc.want) {
			t.Errorf("%v: %+v, want %q", tc.args, rerr, tc.want)
		}
	}
}

// The cli method runs the parsed command and wraps its result; text
// answers (help, CSV) come back to print as they are.
func TestCLIMethod(t *testing.T) {
	a, _, _ := testAPI(t)
	run := func(args ...string) (cliResult, *rpcError) {
		raw, _ := json.Marshal(map[string]any{"args": args, "cwd": `D:\Work`})
		res, rerr := a.call(context.Background(), "cli", raw)
		if rerr != nil {
			return cliResult{}, rerr
		}
		return res.(cliResult), nil
	}
	if r, rerr := run("help"); rerr != nil || !strings.Contains(r.Text, "seaglass-cli") {
		t.Errorf("help %+v %v", r, rerr)
	}
	if r, rerr := run("status"); rerr != nil || r.Output.(apiStatus).Protocol != 1 {
		t.Errorf("status %+v %v", r, rerr)
	}
	if r, rerr := run("playtime", "export", "--csv"); rerr != nil || !strings.HasPrefix(r.Text, "id,title") {
		t.Errorf("csv %+v %v", r, rerr)
	}
	if _, rerr := run("game", "show", "Nothing"); rerr == nil || rerr.Code != rpcInvalidParams {
		t.Errorf("usage %+v", rerr)
	}
	if _, rerr := run("game", "remove", "x"); rerr == nil || rerr.Code != rpcFailed {
		t.Errorf("failed call %+v", rerr)
	}
}
