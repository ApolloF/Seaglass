// Package syncertest serves a stand-in for Syncer's API on a named pipe,
// for tests of the code that talks to it.
package syncertest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"sync/atomic"
	"testing"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Handler answers one call: a result, or an error code and message.
type Handler func(method string, params json.RawMessage) (result any, code int, message string)

var n atomic.Int64

// Serve answers calls on a new pipe until the test ends and returns the
// pipe's name.
func Serve(t *testing.T, h Handler) string {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf(`\\.\pipe\seaglass-test-syncer-%d-%d`, windows.GetCurrentProcessId(), n.Add(1))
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
			go serve(c, h)
		}
	}()
	return name
}

func serve(c net.Conn, h Handler) {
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
		res, code, msg := h(req.Method, req.Params)
		out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if code != 0 {
			out["error"] = map[string]any{"code": code, "message": msg}
		} else {
			out["result"] = res
		}
		b, _ := json.Marshal(out)
		if _, err := c.Write(append(b, '\n')); err != nil {
			return
		}
	}
}
