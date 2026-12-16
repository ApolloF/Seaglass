package platform

import (
	"strings"
	"testing"
)

func TestIsScript(t *testing.T) {
	for p, want := range map[string]bool{`a\x.cmd`: true, `a\X.BAT`: true, `a\x.exe`: false, `a\x.ps1`: false, `a\x.cmd.txt`: false} {
		if got := IsScript(p); got != want {
			t.Errorf("IsScript(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestScriptCommandLineQuotesPathAndPassesArgs(t *testing.T) {
	got, err := ScriptCommandLine(`D:\Games\GTA 6\CNF\series-x.cmd`, ` -mode "my save" `)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got, ` /d /s /c ""D:\Games\GTA 6\CNF\series-x.cmd" -mode "my save""`) || !strings.Contains(strings.ToLower(got), `system32\cmd.exe`) {
		t.Errorf("command line = %s", got)
	}
	got, err = ScriptCommandLine(`C:\g\run.bat`, "")
	if err != nil || !strings.HasSuffix(got, ` /d /s /c ""C:\g\run.bat""`) {
		t.Errorf("no args: %s, %v", got, err)
	}
}

func TestScriptCommandLineRefusesCmdSyntax(t *testing.T) {
	for _, a := range []string{`& calc`, `x | y`, `> out.txt`, `< in`, `^x`, `%PATH%`, `!x!`, `a" & calc & "b"x"`, "a\nb", `"unclosed`} {
		if _, err := ScriptCommandLine(`C:\g\run.cmd`, a); err == nil {
			t.Errorf("args %q were accepted", a)
		}
	}
	for _, p := range []string{`C:\g\100%\run.cmd`, `C:\g\"x\run.cmd`} {
		if _, err := ScriptCommandLine(p, ""); err == nil {
			t.Errorf("path %q was accepted", p)
		}
	}
}
