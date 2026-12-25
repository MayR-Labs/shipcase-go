package launch

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

func lock(f *os.File, alone, wait bool) error {
	var how uint32
	if alone {
		how |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	if !wait {
		how |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	return windows.LockFileEx(windows.Handle(f.Fd()), how, 0, 1, 0, new(windows.Overlapped))
}

func unlock(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, new(windows.Overlapped))
}

// linkDir makes a junction. Unlike a symbolic link, it needs no special rights.
func linkDir(to, at string) error {
	if err := os.Mkdir(at, 0o700); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(longPath(at))
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return &os.PathError{Op: "link", Path: at, Err: err}
	}
	defer windows.CloseHandle(h)

	target, err := windows.UTF16FromString(`\??\` + to)
	if err != nil {
		return err
	}
	shown, err := windows.UTF16FromString(to)
	if err != nil {
		return err
	}
	le := binary.LittleEndian
	a, b := len(target)*2, len(shown)*2 // sizes with the closing zero
	buf := le.AppendUint32(nil, windows.IO_REPARSE_TAG_MOUNT_POINT)
	for _, v := range []int{8 + a + b, 0, 0, a - 2, a, b - 2} {
		buf = le.AppendUint16(buf, uint16(v))
	}
	for _, c := range append(target, shown...) {
		buf = le.AppendUint16(buf, c)
	}
	var n uint32
	if err := windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &buf[0], uint32(len(buf)), nil, 0, &n, nil); err != nil {
		return &os.PathError{Op: "link", Path: at, Err: err}
	}
	return nil
}

func longPath(p string) string {
	if len(p) > 240 {
		return `\\?\` + p
	}
	return p
}

var kernel = windows.NewLazySystemDLL("kernel32.dll")

// doubleClicked tells whether the console was opened just for this program
func doubleClicked() bool {
	var ids [2]uint32
	n, _, _ := kernel.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	return n == 1
}

// noConsole keeps a program out of our console, which would stay open for it
func noConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

// hideConsole leaves the console, which then closes if nobody else is in it
func hideConsole() { kernel.NewProc("FreeConsole").Call() }

func apart(cmd *exec.Cmd) { noConsole(cmd) }

func quit(p *os.Process) { p.Kill() }

func windowArgs(string) []string { return nil }

// waitIfDoubleClicked keeps the window open so that the message can be read
func waitIfDoubleClicked() {
	if doubleClicked() {
		fmt.Fprint(os.Stderr, "\nPress Enter to close this window.")
		fmt.Scanln()
	}
}
