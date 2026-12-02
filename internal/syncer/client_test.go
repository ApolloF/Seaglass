package syncer

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"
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

// TestFakeHelper is not a test: it's "Syncer.exe --api" for the tests
// below, run as a child process of the test binary.
func TestFakeHelper(t *testing.T) {
	switch os.Getenv("SEAGLASS_FAKE_SYNCER") {
	case "":
		return
	case "exit0": // a build without the launcher API, or the pipe is served already
		os.Exit(0)
	case "exit3": // a crash
		os.Exit(3)
	case "stay": // serving (in the tests: slow to open the pipe)
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}
}

func fakeHelper(mode string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestFakeHelper$")
	cmd.Env = append(os.Environ(), "SEAGLASS_FAKE_SYNCER="+mode)
	return cmd
}

var errNoPipe = errors.New("no pipe")

func neverDials(context.Context) (*Client, error) { return nil, errNoPipe }

func TestStartAndDialNoLauncherAPI(t *testing.T) {
	start := time.Now()
	_, err := startAndDial(context.Background(), fakeHelper("exit0"), neverDials, 6*time.Second)
	if !errors.Is(err, ErrNoLauncherAPI) {
		t.Fatalf("err = %v, want ErrNoLauncherAPI", err)
	}
	if d := time.Since(start); d > 4*time.Second {
		t.Errorf("took %v: it should stop once the helper exits, not wait it out", d)
	}
}

func TestStartAndDialServedElsewhere(t *testing.T) {
	// The helper exits because another Syncer serves the pipe: the dial
	// after it works.
	var calls atomic.Int32
	dial := func(context.Context) (*Client, error) {
		if calls.Add(1) == 1 {
			return nil, errNoPipe
		}
		return &Client{}, nil
	}
	c, err := startAndDial(context.Background(), fakeHelper("exit0"), dial, 6*time.Second)
	if err != nil || c == nil {
		t.Fatalf("got %v, %v; want a client", c, err)
	}
}

func TestStartAndDialHelperCrashed(t *testing.T) {
	_, err := startAndDial(context.Background(), fakeHelper("exit3"), neverDials, 6*time.Second)
	if err == nil || errors.Is(err, ErrNoLauncherAPI) {
		t.Fatalf("err = %v, want a crash, not ErrNoLauncherAPI", err)
	}
}

func TestStartAndDialSlowHelper(t *testing.T) {
	// A helper that runs but never opens the pipe in time: Syncer didn't
	// answer, which isn't the same as a build without the API.
	_, err := startAndDial(context.Background(), fakeHelper("stay"), neverDials, 600*time.Millisecond)
	if !errors.Is(err, errNoPipe) {
		t.Fatalf("err = %v, want the dial's error", err)
	}
}
