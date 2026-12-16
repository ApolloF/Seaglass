// Command seaglass-cli controls Seaglass from a terminal or a script
// (docs/cli.md). It only carries the command to Seaglass's control pipe
// and prints the answer: Seaglass itself reads the command, so the CLI
// rarely needs to change when Seaglass does.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"

	"github.com/ApolloF/Seaglass/internal/platform"
	"github.com/ApolloF/Seaglass/internal/settings"
)

// Link-time settings, for tests: the pipe and the settings file to use
// ("" for Seaglass's own).
var (
	pipeName     = `\\.\pipe\seaglass`
	settingsPath = ""
)

// Exit codes.
const (
	exitOK          = 0
	exitFailed      = 1 // the call didn't work
	exitUsage       = 2 // the command was wrong
	exitUnavailable = 3 // Seaglass isn't there, or control by scripts is off
)

const (
	protocol    = 1        // the control pipe's version this CLI speaks
	maxAnswer   = 16 << 20 // bytes in one answer (the whole library)
	startWait   = 30 * time.Second
	defaultWait = 2 * time.Minute
	savesWait   = 3 * time.Minute
)

// env is what run depends on, so tests can stand in for it.
type env struct {
	pipe        string
	settings    string       // Seaglass's settings file
	start       func() error // starts Seaglass for the CLI
	checkServer func(net.Conn) error
	startWait   time.Duration
	stdout      io.Writer
	stderr      io.Writer
}

func main() {
	e := env{
		pipe: pipeName, settings: settingsPath, start: startSeaglass, checkServer: platform.CheckPipeServer,
		startWait: startWait, stdout: os.Stdout, stderr: os.Stderr,
	}
	if e.settings == "" {
		// Not settings.DefaultPath: that creates Seaglass's folder.
		e.settings = filepath.Join(platform.Roaming, "Seaglass", "settings.json")
	}
	os.Exit(run(os.Args[1:], e))
}

// startSeaglass starts the Seaglass.exe next to this program in the tray,
// for the CLI.
func startSeaglass() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	exe := filepath.Join(filepath.Dir(self), "Seaglass.exe")
	if !platform.IsFile(exe) {
		return errors.New("Seaglass.exe isn't next to seaglass-cli.exe")
	}
	cmd := exec.Command(exe, "--for-cli")
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// failure is a reason to stop, with the exit code it gets.
type failure struct {
	code int
	msg  string
}

func (f *failure) Error() string { return f.msg }

func fail(code int, format string, a ...any) *failure {
	return &failure{code, fmt.Sprintf(format, a...)}
}

func run(args []string, e env) int {
	out, err := do(args, e)
	if err != nil {
		var f *failure
		if !errors.As(err, &f) {
			f = &failure{exitFailed, err.Error()}
		}
		fmt.Fprintln(e.stderr, "seaglass-cli: "+f.msg)
		return f.code
	}
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	fmt.Fprint(e.stdout, out)
	return exitOK
}

// do runs one command and returns what to print.
func do(args []string, e env) (string, error) {
	wait, timed := defaultWait, false
	if len(args) > 0 && (args[0] == "--timeout" || strings.HasPrefix(args[0], "--timeout=")) {
		var v string
		switch {
		case args[0] != "--timeout":
			v, args = strings.TrimPrefix(args[0], "--timeout="), args[1:]
		case len(args) > 1:
			v, args = args[1], args[2:]
		}
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			return "", fail(exitUsage, "--timeout needs a duration, like 5m")
		}
		wait, timed = d, true
	}
	if len(args) == 0 {
		args = []string{"help"}
	}
	if !timed && addsSaves(args) {
		// Seaglass waits up to 2 minutes for Syncer to take the save
		// folder; its answer must still arrive.
		wait = savesWait
	}
	if settings.ControlOff(e.settings) {
		return "", fail(exitUnavailable, "control by scripts is off in Seaglass settings (Settings → General → Scripts)")
	}
	method, params, err := request(args)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	conn, err := connect(ctx, e)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c := &client{conn: conn, r: bufio.NewScanner(conn)}
	c.r.Buffer(make([]byte, 64<<10), maxAnswer)
	var st struct {
		Protocol int `json:"protocol"`
	}
	if err := c.call("status", nil, &st, wait); err != nil {
		return "", err
	}
	if st.Protocol != protocol {
		return "", fail(exitUnavailable, "this seaglass-cli doesn't match Seaglass: reinstall Seaglass to update the CLI")
	}
	var res json.RawMessage
	if err := c.call(method, params, &res, wait); err != nil {
		return "", err
	}
	if method != "cli" {
		return pretty(res), nil
	}
	var r struct {
		Output json.RawMessage `json:"output"`
		Text   string          `json:"text"`
	}
	if err := json.Unmarshal(res, &r); err != nil {
		return "", err
	}
	if r.Text != "" {
		return r.Text, nil
	}
	return pretty(r.Output), nil
}

// addsSaves reports whether a command adds a game with its save folder,
// which has Seaglass wait for Syncer.
func addsSaves(args []string) bool {
	if len(args) >= 2 && args[0] == "call" {
		return args[1] == "addGame" && len(args) > 2 && strings.Contains(args[2], `"saves"`)
	}
	if len(args) < 2 || args[0] != "game" || args[1] != "add" {
		return false
	}
	for _, a := range args[2:] {
		if a == "--saves" || strings.HasPrefix(a, "--saves=") {
			return true
		}
	}
	return false
}

// request is the call a command makes: "call <method> [json]" as it is,
// anything else as typed, for Seaglass to read.
func request(args []string) (string, any, error) {
	if args[0] != "call" {
		cwd, _ := os.Getwd()
		return "cli", map[string]any{"args": args, "cwd": cwd}, nil
	}
	if len(args) < 2 || len(args) > 3 {
		return "", nil, fail(exitUsage, "call <method> [json params]")
	}
	if len(args) == 2 {
		return args[1], nil, nil
	}
	if !json.Valid([]byte(args[2])) {
		return "", nil, fail(exitUsage, "the params aren't valid JSON")
	}
	return args[1], json.RawMessage(args[2]), nil
}

// connect reaches Seaglass's pipe, starting Seaglass when nothing serves
// it, and makes sure it's this Windows user's Seaglass.
func connect(ctx context.Context, e env) (net.Conn, error) {
	conn, err := dial(ctx, e.pipe)
	if errors.Is(err, os.ErrNotExist) {
		if serr := e.start(); serr != nil {
			return nil, fail(exitUnavailable, "Seaglass didn't start: %v", serr)
		}
		deadline := time.Now().Add(e.startWait)
		for {
			if conn, err = dial(ctx, e.pipe); err == nil || time.Now().After(deadline) || ctx.Err() != nil {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if err != nil {
			return nil, fail(exitUnavailable, "Seaglass didn't start (is control by scripts on in its settings?)")
		}
	}
	if err != nil {
		return nil, fail(exitUnavailable, "can't reach Seaglass: %v", err)
	}
	if err := e.checkServer(conn); err != nil {
		conn.Close()
		return nil, fail(exitUnavailable, "won't talk to the Seaglass pipe: %v", err)
	}
	return conn, nil
}

func dial(ctx context.Context, name string) (net.Conn, error) {
	dctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return winio.DialPipeContext(dctx, name)
}

type client struct {
	conn net.Conn
	r    *bufio.Scanner
	next int
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// call sends one request and waits for its answer.
func (c *client) call(method string, params, out any, wait time.Duration) error {
	c.next++
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.next, "method": method, "params": params})
	if err != nil {
		return err
	}
	if _, err := c.conn.Write(append(b, '\n')); err != nil {
		return timeoutOr(err, wait)
	}
	for c.r.Scan() {
		var m struct {
			ID     *int            `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *rpcError       `json:"error"`
		}
		if json.Unmarshal(c.r.Bytes(), &m) != nil || m.ID == nil || *m.ID != c.next {
			continue
		}
		if e := m.Error; e != nil {
			if e.Code == -32602 {
				return fail(exitUsage, "%s", e.Message)
			}
			return fail(exitFailed, "%s", e.Message)
		}
		return json.Unmarshal(m.Result, out)
	}
	if err := c.r.Err(); err != nil {
		return timeoutOr(err, wait)
	}
	return fail(exitFailed, "Seaglass closed the connection")
}

func timeoutOr(err error, wait time.Duration) error {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return fail(exitFailed, "no answer from Seaglass within %v (a longer --timeout may help)", wait)
	}
	return err
}

// pretty indents JSON for people reading it.
func pretty(raw json.RawMessage) string {
	var b bytes.Buffer
	if len(raw) == 0 {
		return "null"
	}
	if json.Indent(&b, raw, "", "  ") != nil {
		return string(raw)
	}
	return b.String()
}
