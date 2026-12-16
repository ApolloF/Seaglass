package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"github.com/ApolloF/Seaglass/internal/platform"
)

// answer is how the stand-in Seaglass answers a method: a result, or an
// error code and message; hang never answers.
type answer struct {
	result any
	code   int
	msg    string
	hang   bool
}

var pipes atomic.Int64

// serve stands in for Seaglass's control pipe and returns its name.
func serve(t *testing.T, answers map[string]answer, got *[]json.RawMessage) string {
	t.Helper()
	name := fmt.Sprintf(`\\.\pipe\seaglass-cli-test-%d-%d`, os.Getpid(), pipes.Add(1))
	serveAt(t, name, answers, got)
	return name
}

func serveAt(t *testing.T, name string, answers map[string]answer, got *[]json.RawMessage) {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	l, err := winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + u.User.Sid.String() + ")"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc := bufio.NewScanner(c)
				for sc.Scan() {
					var req struct {
						ID     json.RawMessage `json:"id"`
						Method string          `json:"method"`
						Params json.RawMessage `json:"params"`
					}
					if json.Unmarshal(sc.Bytes(), &req) != nil {
						return
					}
					if got != nil && req.Method != "status" {
						*got = append(*got, append(json.RawMessage(nil), sc.Bytes()...))
					}
					a, ok := answers[req.Method]
					if !ok {
						a = answer{code: -32601, msg: "unknown method"}
					}
					if a.hang {
						continue
					}
					m := map[string]any{"jsonrpc": "2.0", "id": req.ID}
					if a.code != 0 {
						m["error"] = map[string]any{"code": a.code, "message": a.msg}
					} else {
						m["result"] = a.result
					}
					b, _ := json.Marshal(m)
					_, _ = c.Write(append(b, '\n'))
				}
			}(c)
		}
	}()
}

var status = answer{result: map[string]any{"protocol": 1, "version": "v9"}}

type result struct {
	code           int
	stdout, stderr string
	started        int
}

func runWith(t *testing.T, pipe string, args []string, tweak func(*env)) result {
	t.Helper()
	var out, errOut bytes.Buffer
	var r result
	e := env{
		pipe: pipe, settings: filepath.Join(t.TempDir(), "settings.json"),
		start:       func() error { r.started++; return nil },
		checkServer: platform.CheckPipeServer,
		startWait:   300 * time.Millisecond, stdout: &out, stderr: &errOut,
	}
	if tweak != nil {
		tweak(&e)
	}
	r.code = run(args, e)
	r.stdout, r.stderr = out.String(), errOut.String()
	return r
}

func TestCommandsGoToSeaglassAsTyped(t *testing.T) {
	var got []json.RawMessage
	pipe := serve(t, map[string]answer{
		"status": status,
		"cli":    {result: map[string]any{"output": map[string]any{"id": 3, "title": "Hades"}}},
	}, &got)
	r := runWith(t, pipe, []string{"game", "show", "Hades"}, nil)
	if r.code != exitOK || r.stdout != "{\n  \"id\": 3,\n  \"title\": \"Hades\"\n}\n" || r.started != 0 {
		t.Fatalf("%+v", r)
	}
	var req struct {
		Params struct {
			Args []string `json:"args"`
			Cwd  string   `json:"cwd"`
		} `json:"params"`
	}
	_ = json.Unmarshal(got[0], &req)
	wd, _ := os.Getwd()
	if strings.Join(req.Params.Args, " ") != "game show Hades" || req.Params.Cwd != wd {
		t.Errorf("sent %s", got[0])
	}
}

func TestTextIsPrintedAsItIs(t *testing.T) {
	pipe := serve(t, map[string]answer{"status": status, "cli": {result: map[string]any{"text": "id,title\n1,X"}}}, nil)
	if r := runWith(t, pipe, []string{"playtime", "export", "--csv"}, nil); r.code != exitOK || r.stdout != "id,title\n1,X\n" {
		t.Errorf("%+v", r)
	}
}

func TestCallSendsAMethodAsItIs(t *testing.T) {
	var got []json.RawMessage
	pipe := serve(t, map[string]answer{"status": status, "game": {result: map[string]any{"id": 4}}}, &got)
	if r := runWith(t, pipe, []string{"call", "game", `{"id":4}`}, nil); r.code != exitOK || !strings.Contains(r.stdout, `"id": 4`) {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(string(got[0]), `"params":{"id":4}`) {
		t.Errorf("sent %s", got[0])
	}
	if r := runWith(t, pipe, []string{"call", "game", `{id:4}`}, nil); r.code != exitUsage {
		t.Errorf("bad json: %+v", r)
	}
	if r := runWith(t, pipe, []string{"call"}, nil); r.code != exitUsage {
		t.Errorf("no method: %+v", r)
	}
}

func TestExitCodes(t *testing.T) {
	pipe := serve(t, map[string]answer{"status": status, "cli": {code: -32000, msg: "Hades is running"}}, nil)
	if r := runWith(t, pipe, []string{"game", "remove", "Hades"}, nil); r.code != exitFailed || !strings.Contains(r.stderr, "Hades is running") {
		t.Errorf("failed: %+v", r)
	}
	pipe = serve(t, map[string]answer{"status": status, "cli": {code: -32602, msg: "unknown command"}}, nil)
	if r := runWith(t, pipe, []string{"dance"}, nil); r.code != exitUsage || !strings.Contains(r.stderr, "unknown command") {
		t.Errorf("usage: %+v", r)
	}
	pipe = serve(t, map[string]answer{"status": {result: map[string]any{"protocol": 2}}}, nil)
	if r := runWith(t, pipe, []string{"games"}, nil); r.code != exitUnavailable || !strings.Contains(r.stderr, "reinstall Seaglass") {
		t.Errorf("newer protocol: %+v", r)
	}
	if r := runWith(t, pipe, []string{"--timeout", "soon", "games"}, nil); r.code != exitUsage {
		t.Errorf("bad timeout: %+v", r)
	}
}

// Switched off in Seaglass's settings: nothing is started or asked, and
// help says only that.
func TestSwitchedOff(t *testing.T) {
	pipe := serve(t, map[string]answer{"status": status}, nil)
	for _, args := range [][]string{{"games"}, {"help"}, nil} {
		r := runWith(t, pipe, args, func(e *env) {
			if err := os.WriteFile(e.settings, []byte(`{"noControlAPI":true}`), 0o644); err != nil {
				t.Fatal(err)
			}
			e.checkServer = func(net.Conn) error { t.Error("connected"); return nil }
		})
		if r.code != exitUnavailable || r.started != 0 || r.stdout != "" || !strings.Contains(r.stderr, "control by scripts is off") {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestStartsSeaglassWhenNothingServes(t *testing.T) {
	missing := fmt.Sprintf(`\\.\pipe\seaglass-cli-test-none-%d`, os.Getpid())
	r := runWith(t, missing, []string{"games"}, nil)
	if r.code != exitUnavailable || r.started != 1 || !strings.Contains(r.stderr, "didn't start") {
		t.Errorf("%+v", r)
	}
	r = runWith(t, missing, []string{"games"}, func(e *env) {
		e.start = func() error { return errors.New("Seaglass.exe isn't next to seaglass-cli.exe") }
	})
	if r.code != exitUnavailable || !strings.Contains(r.stderr, "isn't next to") {
		t.Errorf("can't start: %+v", r)
	}
	// It's asked once it has started.
	late := missing + "-late"
	r = runWith(t, late, []string{"status"}, func(e *env) {
		e.startWait = 5 * time.Second
		e.start = func() error {
			go func() {
				time.Sleep(500 * time.Millisecond)
				serveAt(t, late, map[string]answer{"status": status, "cli": {result: map[string]any{"output": true}}}, nil)
			}()
			return nil
		}
	})
	if r.code != exitOK || r.stdout != "true\n" {
		t.Errorf("started: %+v", r)
	}
}

func TestRefusesAPipeOfAnotherUser(t *testing.T) {
	pipe := serve(t, map[string]answer{"status": status}, nil)
	r := runWith(t, pipe, []string{"games"}, func(e *env) {
		e.checkServer = func(net.Conn) error { return platform.ErrPipeOtherUser }
	})
	if r.code != exitUnavailable || !strings.Contains(r.stderr, "another user") {
		t.Errorf("%+v", r)
	}
}

func TestTimeout(t *testing.T) {
	pipe := serve(t, map[string]answer{"status": status, "cli": {hang: true}}, nil)
	began := time.Now()
	r := runWith(t, pipe, []string{"--timeout=300ms", "rescan"}, nil)
	if r.code != exitFailed || !strings.Contains(r.stderr, "no answer from Seaglass within 300ms") {
		t.Errorf("%+v", r)
	}
	if time.Since(began) > 5*time.Second {
		t.Errorf("took %v", time.Since(began))
	}
}

// The built program against a stand-in Seaglass, settings and pipe set at
// link time.
func TestBuiltCLI(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the CLI")
	}
	dir := t.TempDir()
	pipe := serve(t, map[string]answer{"status": status, "cli": {result: map[string]any{"output": []int{1, 2}}}}, nil)
	settingsFile := filepath.Join(dir, "settings.json")
	exe := filepath.Join(dir, "seaglass-cli.exe")
	build := exec.Command("go", "build", "-o", exe, "-ldflags", "-X main.pipeName="+pipe+" -X main.settingsPath="+settingsFile, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.Command(exe, "games").Output()
	if err != nil || string(out) != "[\n  1,\n  2\n]\n" {
		t.Errorf("games: %q %v", out, err)
	}
	if err := os.WriteFile(settingsFile, []byte(`{"noControlAPI":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var ee *exec.ExitError
	if _, err := exec.Command(exe, "games").Output(); !errors.As(err, &ee) || ee.ExitCode() != exitUnavailable {
		t.Errorf("switched off: %v", err)
	}
}

func TestAddingSavesWaitsLonger(t *testing.T) {
	for args, want := range map[string]bool{
		"game add --name A --program a.exe --saves S": true,
		"game add --name A --saves=S":                 true,
		"game add --name A --program a.exe":           false,
		`call addGame {"saves":"C:\\S"}`:              true,
		"game set x --title --saves":                  false,
	} {
		if got := addsSaves(strings.Fields(args)); got != want {
			t.Errorf("%s: %v", args, got)
		}
	}
}
