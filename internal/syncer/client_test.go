package syncer

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/ApolloF/Seaglass/internal/syncer/syncertest"
)

func TestVersions(t *testing.T) {
	for _, tc := range []struct {
		v    string
		want bool // has the API
	}{
		{"0.8.0", false}, {"0.10.9", false}, {"0.11.0", true}, {"0.11.1", true}, {"1.0.0", true}, {"0.11", true}, {"0.12.0-rc1", true}, {"", false},
	} {
		if got := (Install{Version: tc.v}).API(); got != tc.want {
			t.Errorf("API(%q) = %v, want %v", tc.v, got, tc.want)
		}
	}
}

func TestAddFolder(t *testing.T) {
	var got map[string]any
	name := syncertest.Serve(t, func(method string, params json.RawMessage) (any, int, string) {
		switch method {
		case "addFolder":
			_ = json.Unmarshal(params, &got)
			return map[string]any{"id": "game"}, 0, ""
		}
		return nil, -32601, "unknown method"
	})
	ctx := context.Background()
	c, err := DialPipe(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.AddFolder(ctx, "Portal", `D:\Saves\Portal`); err != nil {
		t.Fatal(err)
	}
	if got["label"] != "Portal" || got["path"] != `D:\Saves\Portal` || got["sync"] != true {
		t.Errorf("params = %v", got)
	}
}

// A Syncer from before addFolder says it doesn't know the method.
func TestAddFolderOnOlderSyncer(t *testing.T) {
	name := syncertest.Serve(t, func(string, json.RawMessage) (any, int, string) { return nil, -32601, "unknown method" })
	ctx := context.Background()
	c, err := DialPipe(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.AddFolder(ctx, "Portal", `D:\Saves\Portal`); !UnknownMethod(err) {
		t.Errorf("err = %v", err)
	}
}
