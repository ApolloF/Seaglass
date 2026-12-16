package platform

import (
	"errors"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrPipeOtherUser means a named pipe is served by another Windows user's
// process, which may be posing as the app that should serve it.
var ErrPipeOtherUser = errors.New("the pipe belongs to another user")

// CheckPipeServer makes sure the process serving the named pipe conn is
// connected to runs as this Windows user.
func CheckPipeServer(conn net.Conn) error {
	f, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("can't check who serves the pipe")
	}
	var pid uint32
	if r, _, err := procGetNamedPipeServerProcessID.Call(f.Fd(), uintptr(unsafe.Pointer(&pid))); r == 0 {
		return err
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	theirs, err := tok.GetTokenUser()
	if err != nil {
		return err
	}
	mine, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	if !windows.EqualSid(theirs.User.Sid, mine.User.Sid) {
		return ErrPipeOtherUser
	}
	return nil
}

var procGetNamedPipeServerProcessID = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNamedPipeServerProcessId")
