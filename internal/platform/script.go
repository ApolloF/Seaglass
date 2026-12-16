package platform

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IsScript reports whether p is a batch script (.cmd or .bat), which only
// runs through cmd.exe.
func IsScript(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	return ext == ".cmd" || ext == ".bat"
}

// ScriptCommandLine is the cmd.exe command line that runs script with a raw
// argument string. cmd.exe reads the whole line itself, so what it treats
// as syntax (& | < > ^ and %variables%, ! with delayed expansion) must not
// reach it: the arguments and the path are refused when they hold any, or a
// quote that could end the quoting early.
func ScriptCommandLine(script, args string) (string, error) {
	args = strings.TrimSpace(args)
	if strings.ContainsAny(script, "\"%\r\n\x00") {
		return "", errors.New("this script's path has a character cmd.exe can't take safely (\" or %)")
	}
	if err := CheckScriptArgs(args); err != nil {
		return "", err
	}
	line := `"` + script + `"`
	if args != "" {
		line += " " + args
	}
	// With /s cmd.exe drops the outer pair of quotes and runs the rest as is.
	return syscall.EscapeArg(filepath.Join(WindowsDir, "System32", "cmd.exe")) + ` /d /s /c "` + line + `"`, nil
}

// CheckScriptArgs refuses arguments that would let a script's command line
// run something else through cmd.exe.
func CheckScriptArgs(args string) error {
	if strings.ContainsAny(args, "&|<>^%!\r\n\x00") || strings.Count(args, `"`)%2 != 0 {
		return errors.New("a script's arguments can't have & | < > ^ % ! or an unclosed quote")
	}
	return nil
}

// startScript runs a batch script in its own console, minimized and
// without taking the focus from whatever is in front. Go's exec can't set
// the show state, so it goes through CreateProcess directly.
func startScript(script, args, workDir string) (int, error) {
	cmdLine, err := ScriptCommandLine(script, args)
	if err != nil {
		return 0, err
	}
	cmdExe := filepath.Join(WindowsDir, "System32", "cmd.exe")
	app, err := windows.UTF16PtrFromString(cmdExe)
	if err != nil {
		return 0, err
	}
	line, err := windows.UTF16PtrFromString(cmdLine)
	if err != nil {
		return 0, err
	}
	dir, err := windows.UTF16PtrFromString(workDir)
	if err != nil {
		return 0, err
	}
	si := windows.StartupInfo{Flags: windows.STARTF_USESHOWWINDOW, ShowWindow: windows.SW_SHOWMINNOACTIVE}
	si.Cb = uint32(unsafe.Sizeof(si))
	flags := uint32(windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NEW_CONSOLE)
	var pi windows.ProcessInformation
	// Breaking away from a job isn't allowed everywhere; try once without.
	err = windows.CreateProcess(app, line, nil, nil, false, flags|windows.CREATE_BREAKAWAY_FROM_JOB, nil, dir, &si, &pi)
	if err != nil {
		err = windows.CreateProcess(app, line, nil, nil, false, flags, nil, dir, &si, &pi)
	}
	if err != nil {
		return 0, err
	}
	_ = windows.CloseHandle(pi.Thread)
	_ = windows.CloseHandle(pi.Process)
	return int(pi.ProcessId), nil
}
