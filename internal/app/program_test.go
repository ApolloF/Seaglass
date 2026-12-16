package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsProgramTakesExeAndScriptsOnly(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string]bool{"a.exe": true, "b.CMD": true, "c.bat": true, "d.ps1": false, "e.txt": false} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := isProgram(p); got != want {
			t.Errorf("isProgram(%s) = %v, want %v", name, got, want)
		}
	}
	if isProgram(filepath.Join(dir, "missing.cmd")) {
		t.Error("a script that isn't there was accepted")
	}
}
