package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ApolloF/Seaglass/internal/library"
)

// The commands seaglass-cli sends as they were typed: the app parses them,
// so the CLI itself rarely needs to change (an update swaps only
// Seaglass.exe). Each turns into one of the control pipe's methods.

// cliHelp is what "seaglass-cli help" prints.
const cliHelp = `seaglass-cli controls Seaglass from a terminal or a script.
Every <game> is an id (see "games") or the game's exact title, any case.

  status                              version, and the game running now
  games                               every game in the library
  game show <game>                    one game
  game add --name N --program P [--args A] [--folder F] [--quit-args Q] [--saves S]
                                      add a game by hand (.exe, .cmd or .bat);
                                      --saves has Syncer sync its save folder
  game remove <game>                  remove a game added by hand
  game set <game> [--title T] [--hidden on|off] [--favorite on|off]
               [--collections a,b] [--pad-mode auto|native|xbox|steam]
  game launch <game> [--program P] [--args A] [--quit-args Q]
  game launch <game> --reset          back to how the scan found it
  game meta <game> [--description D] [--developers a,b] [--publishers a,b]
               [--genres a,b] [--release-date YYYY-MM-DD]   "" clears one
  game art <game> cover|backdrop|hero|logo <file>   PNG, JPEG or WebP
  game match <game> <steamAppId> [--name N]
  game refresh <game>                 fetch its details and art again
  playtime <game>                     playtime and this PC's corrections
  playtime set <game> <duration>      correct the total (90m, 12h30m, 2h, 3600)
  playtime add <game> <+-duration>    add (or with -, take away) time
  playtime undo <game>                undo this PC's last correction
  playtime export [--csv]             every game's playtime
  play <game>                         start a game
  rescan                              look for games again
  help                                this text

  call <method> [json]                call a pipe method directly (docs/api.md)
  --timeout <duration>                wait longer than 2 minutes for an answer

Paths can be relative to the current folder. Exit codes: 0 done, 1 failed,
2 wrong command, 3 Seaglass not available.`

// cliCall is a parsed command: a method and its params, or help.
type cliCall struct {
	method string
	params map[string]any
	help   bool
}

// cliResult is what the cli method answers: the method's result, or
// text to print as it is (help, CSV).
type cliResult struct {
	Output any    `json:"output,omitempty"`
	Text   string `json:"text,omitempty"`
}

func (a *controlAPI) cli(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	p, rerr := params[struct {
		Args []string `json:"args"`
		Cwd  string   `json:"cwd"`
	}](raw)
	if rerr != nil {
		return nil, rerr
	}
	call, rerr := a.parseCLI(p.Args, p.Cwd)
	if rerr != nil {
		return nil, rerr
	}
	if call.help {
		return cliResult{Text: cliHelp}, nil
	}
	b, err := json.Marshal(call.params)
	if err != nil {
		return nil, failed(err)
	}
	res, rerr := a.call(ctx, call.method, b)
	if rerr != nil {
		return nil, rerr
	}
	if s, ok := res.(string); ok {
		return cliResult{Text: s}, nil
	}
	return cliResult{Output: res}, nil
}

// cliArgs are a command's words after the command itself: positional
// words and --options (--name value or --name=value).
type cliArgs struct {
	pos   []string
	opts  map[string]string
	flags map[string]bool
}

// splitArgs separates options from positional words. values are the
// options that take a value, flags those that don't.
func splitArgs(args []string, values, flags []string) (cliArgs, *rpcError) {
	out := cliArgs{opts: map[string]string{}, flags: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		s := args[i]
		if !strings.HasPrefix(s, "--") {
			out.pos = append(out.pos, s)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimPrefix(s, "--"), "=")
		switch {
		case slices.Contains(flags, name):
			if hasVal {
				return out, badParams("--%s takes no value", name)
			}
			out.flags[name] = true
		case slices.Contains(values, name):
			if !hasVal {
				if i+1 >= len(args) {
					return out, badParams("--%s needs a value", name)
				}
				i++
				val = args[i]
			}
			out.opts[name] = val
		default:
			return out, badParams("unknown option --%s (see help)", name)
		}
	}
	return out, nil
}

// parseCLI turns a command line into a method call, resolving games by id
// or title and paths against cwd.
func (a *controlAPI) parseCLI(args []string, cwd string) (cliCall, *rpcError) {
	if len(args) == 0 {
		return cliCall{}, badParams("no command (see help)")
	}
	cmd, rest := args[0], args[1:]
	plain := func(method string) (cliCall, *rpcError) {
		if len(rest) > 0 {
			return cliCall{}, badParams("%s takes no arguments", cmd)
		}
		return cliCall{method: method, params: map[string]any{}}, nil
	}
	switch cmd {
	case "help", "--help", "-h":
		return cliCall{help: true}, nil
	case "status":
		return plain("status")
	case "games":
		return plain("games")
	case "rescan":
		return plain("rescan")
	case "play":
		return a.gameOnly("play", rest)
	case "game":
		if len(rest) == 0 {
			return cliCall{}, badParams("game what? (see help)")
		}
		return a.parseGame(rest[0], rest[1:], cwd)
	case "playtime":
		return a.parsePlaytime(rest)
	}
	return cliCall{}, badParams("unknown command %q (see help)", cmd)
}

// gameOnly is a command whose one argument is a game.
func (a *controlAPI) gameOnly(method string, rest []string) (cliCall, *rpcError) {
	if len(rest) != 1 {
		return cliCall{}, badParams("which game? (one id or title)")
	}
	g, rerr := a.findGame(rest[0])
	if rerr != nil {
		return cliCall{}, rerr
	}
	return cliCall{method: method, params: map[string]any{"id": g.ID}}, nil
}

func (a *controlAPI) parseGame(sub string, rest []string, cwd string) (cliCall, *rpcError) {
	switch sub {
	case "show":
		return a.gameOnly("game", rest)
	case "remove":
		return a.gameOnly("removeGame", rest)
	case "refresh":
		return a.gameOnly("refreshMetadata", rest)
	case "add":
		in, rerr := splitArgs(rest, []string{"name", "program", "args", "folder", "quit-args", "saves"}, nil)
		if rerr != nil {
			return cliCall{}, rerr
		}
		if len(in.pos) > 0 {
			return cliCall{}, badParams("unexpected %q: give the name with --name", in.pos[0])
		}
		p := map[string]any{"name": in.opts["name"]}
		for opt, key := range map[string]string{"program": "program", "folder": "folder", "saves": "saves"} {
			if v, ok := in.opts[opt]; ok {
				path, rerr := cliPath(v, cwd)
				if rerr != nil {
					return cliCall{}, rerr
				}
				p[key] = path
			}
		}
		if _, ok := p["program"]; !ok {
			return cliCall{}, badParams("--program is required")
		}
		setOpt(p, in, "args", "args")
		setOpt(p, in, "quit-args", "quitArgs")
		return cliCall{method: "addGame", params: p}, nil
	}
	if len(rest) == 0 {
		return cliCall{}, badParams("which game?")
	}
	switch sub {
	case "set", "launch", "meta", "art", "match":
	default:
		return cliCall{}, badParams("unknown command \"game %s\" (see help)", sub)
	}
	g, rerr := a.findGame(rest[0])
	if rerr != nil {
		return cliCall{}, rerr
	}
	rest = rest[1:]
	p := map[string]any{"id": g.ID}
	switch sub {
	case "set":
		in, rerr := splitArgs(rest, []string{"title", "hidden", "favorite", "collections", "pad-mode"}, nil)
		if rerr != nil {
			return cliCall{}, rerr
		}
		if rerr := noPositional(in); rerr != nil {
			return cliCall{}, rerr
		}
		setOpt(p, in, "title", "title")
		setOpt(p, in, "pad-mode", "padMode")
		for _, opt := range []string{"hidden", "favorite"} {
			if v, ok := in.opts[opt]; ok {
				on, rerr := onOff(opt, v)
				if rerr != nil {
					return cliCall{}, rerr
				}
				p[opt] = on
			}
		}
		if v, ok := in.opts["collections"]; ok {
			p["collections"] = commaList(v)
		}
		if len(p) == 1 {
			return cliCall{}, badParams("nothing to set (see help)")
		}
		return cliCall{method: "setGame", params: p}, nil
	case "launch":
		in, rerr := splitArgs(rest, []string{"program", "args", "quit-args"}, []string{"reset"})
		if rerr != nil {
			return cliCall{}, rerr
		}
		if rerr := noPositional(in); rerr != nil {
			return cliCall{}, rerr
		}
		if in.flags["reset"] {
			if len(in.opts) > 0 {
				return cliCall{}, badParams("--reset goes on its own")
			}
			return cliCall{method: "resetLaunch", params: p}, nil
		}
		if v, ok := in.opts["program"]; ok {
			path, rerr := cliPath(v, cwd)
			if rerr != nil {
				return cliCall{}, rerr
			}
			p["program"] = path
		}
		setOpt(p, in, "args", "args")
		setOpt(p, in, "quit-args", "quitArgs")
		if len(p) == 1 {
			return cliCall{}, badParams("nothing to set: --program, --args, --quit-args or --reset")
		}
		return cliCall{method: "setLaunch", params: p}, nil
	case "meta":
		in, rerr := splitArgs(rest, []string{"description", "developers", "publishers", "genres", "release-date"}, nil)
		if rerr != nil {
			return cliCall{}, rerr
		}
		if rerr := noPositional(in); rerr != nil {
			return cliCall{}, rerr
		}
		setOpt(p, in, "description", "description")
		setOpt(p, in, "release-date", "releaseDate")
		for _, opt := range []string{"developers", "publishers", "genres"} {
			if v, ok := in.opts[opt]; ok {
				p[opt] = commaList(v)
			}
		}
		if len(p) == 1 {
			return cliCall{}, badParams("nothing to set (see help)")
		}
		return cliCall{method: "setMeta", params: p}, nil
	case "art":
		if len(rest) != 2 {
			return cliCall{}, badParams("game art <game> cover|backdrop|hero|logo <file>")
		}
		if _, ok := artKinds[rest[0]]; !ok {
			return cliCall{}, badParams("the kind of art is cover, backdrop, hero or logo")
		}
		file, rerr := cliPath(rest[1], cwd)
		if rerr != nil {
			return cliCall{}, rerr
		}
		p["kind"], p["file"] = rest[0], file
		return cliCall{method: "setArt", params: p}, nil
	}
	// match
	in, rerr := splitArgs(rest, []string{"name"}, nil)
	if rerr != nil {
		return cliCall{}, rerr
	}
	if len(in.pos) != 1 {
		return cliCall{}, badParams("game match <game> <steamAppId> [--name N]")
	}
	app, err := strconv.Atoi(in.pos[0])
	if err != nil || app <= 0 {
		return cliCall{}, badParams("%q isn't a Steam app id", in.pos[0])
	}
	p["steamAppId"] = app
	p["name"] = g.DisplayTitle()
	setOpt(p, in, "name", "name")
	return cliCall{method: "setMatch", params: p}, nil
}

func (a *controlAPI) parsePlaytime(rest []string) (cliCall, *rpcError) {
	if len(rest) == 0 {
		return cliCall{}, badParams("playtime of which game?")
	}
	switch rest[0] {
	case "export":
		in, rerr := splitArgs(rest[1:], nil, []string{"csv"})
		if rerr != nil {
			return cliCall{}, rerr
		}
		if rerr := noPositional(in); rerr != nil {
			return cliCall{}, rerr
		}
		return cliCall{method: "exportPlaytime", params: map[string]any{"csv": in.flags["csv"]}}, nil
	case "undo":
		return a.gameOnly("undoPlaytime", rest[1:])
	case "set", "add":
		if len(rest) != 3 {
			return cliCall{}, badParams("playtime %s <game> <duration>", rest[0])
		}
		g, rerr := a.findGame(rest[1])
		if rerr != nil {
			return cliCall{}, rerr
		}
		secs, err := parseSeconds(rest[2])
		if err != nil || rest[0] == "set" && secs < 0 {
			return cliCall{}, badParams("%q isn't a duration (90m, 12h30m, 2h or seconds)", rest[2])
		}
		method := map[string]string{"set": "setPlaytime", "add": "addPlaytime"}[rest[0]]
		return cliCall{method: method, params: map[string]any{"id": g.ID, "seconds": secs}}, nil
	}
	return a.gameOnly("playtime", rest)
}

// findGame finds a game by id, or by its exact title in any case.
func (a *controlAPI) findGame(s string) (library.Game, *rpcError) {
	s = strings.TrimSpace(s)
	if id, err := strconv.ParseInt(s, 10, 64); err == nil {
		if g, ok := a.c.Lib.Get(id); ok {
			return g, nil
		}
	}
	if s == "" {
		return library.Game{}, badParams("which game?")
	}
	var exact, near []library.Game
	low := strings.ToLower(s)
	for _, g := range a.c.Lib.Games() {
		switch {
		case strings.EqualFold(g.DisplayTitle(), s) || strings.EqualFold(g.Title, s):
			exact = append(exact, g)
		case strings.Contains(strings.ToLower(g.DisplayTitle()), low):
			near = append(near, g)
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(exact) > 1:
		return library.Game{}, badParams("several games are called %q, use the id: %s", s, gameList(exact))
	case len(near) > 0:
		return library.Game{}, badParams("no game is called %q; did you mean %s", s, gameList(near))
	}
	return library.Game{}, badParams("no game is called %q (see games)", s)
}

// gameList names a few games with their ids.
func gameList(gs []library.Game) string {
	var parts []string
	for i, g := range gs {
		if i == 10 {
			parts = append(parts, fmt.Sprintf("and %d more", len(gs)-i))
			break
		}
		parts = append(parts, fmt.Sprintf("%d %s (%s)", g.ID, g.DisplayTitle(), g.SourceLabel))
	}
	return strings.Join(parts, ", ")
}

// cliPath makes a path typed in the terminal absolute, against the
// terminal's folder.
func cliPath(p, cwd string) (string, *rpcError) {
	if p == "" || filepath.IsAbs(p) {
		return p, nil
	}
	if !filepath.IsAbs(cwd) {
		return "", badParams("%q is relative, but the current folder isn't known", p)
	}
	return filepath.Join(cwd, p), nil
}

func setOpt(p map[string]any, in cliArgs, opt, key string) {
	if v, ok := in.opts[opt]; ok {
		p[key] = v
	}
}

func noPositional(in cliArgs) *rpcError {
	if len(in.pos) > 0 {
		return badParams("unexpected %q (see help)", in.pos[0])
	}
	return nil
}

func onOff(opt, v string) (bool, *rpcError) {
	switch strings.ToLower(v) {
	case "on", "true", "yes":
		return true, nil
	case "off", "false", "no":
		return false, nil
	}
	return false, badParams("--%s is on or off", opt)
}

// commaList splits "a, b" into names; "" is no names.
func commaList(v string) []string {
	out := []string{}
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// parseSeconds reads a duration: 90m, 12h30m, 2h, -1h, or plain seconds.
func parseSeconds(s string) (int64, error) {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	return int64(d / time.Second), nil
}
