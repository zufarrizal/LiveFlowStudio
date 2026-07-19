//go:build windows

package integrations

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	getForegroundWindowProcedure      = syscall.NewLazyDLL("user32.dll").NewProc("GetForegroundWindow")
	getWindowThreadProcessIDProcedure = syscall.NewLazyDLL("user32.dll").NewProc("GetWindowThreadProcessId")
)

func foregroundProcessName() (string, error) {
	window, _, _ := getForegroundWindowProcedure.Call()
	if window == 0 {
		return "", errors.New("no foreground application is active")
	}
	var processID uint32
	_, _, _ = getWindowThreadProcessIDProcedure.Call(window, uintptr(unsafe.Pointer(&processID)))
	if processID == 0 {
		return "", errors.New("could not identify the foreground application")
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, processID)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(process)
	buffer := make([]uint16, 32768)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(process, 0, &buffer[0], &size); err != nil {
		return "", err
	}
	return strings.ToLower(filepath.Base(windows.UTF16ToString(buffer[:size]))), nil
}
