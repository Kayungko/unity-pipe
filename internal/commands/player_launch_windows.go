package commands

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

var createPlayerMutex = kernel32.NewProc("CreateMutexW")

// Windows Players publish one runtime descriptor per executable directory.
// Keep a named object alive through shutdown, including the interval before a
// new descriptor exists. No lock file is added to the immutable build tree.
func reservePlayerDirectory(directory string) (func(), error) {
	dir, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return nil, batchErr("PlayerStartupFailed", err.Error())
	}
	key := sha256.Sum256([]byte(strings.ToUpper(dir)))
	name, err := syscall.UTF16PtrFromString(fmt.Sprintf(`Local\upipe-player-%x`, key))
	if err != nil {
		return nil, err
	}
	// Only object existence matters. Never acquire thread ownership.
	handle, _, callErr := createPlayerMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return nil, batchErr("PlayerStartupFailed", "cannot reserve Player directory: "+callErr.Error())
	}
	release := func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }
	if callErr == syscall.ERROR_ALREADY_EXISTS {
		release()
		return nil, protocol.ErrBusy("another upipe launch is using this Player directory", nil)
	}
	// Also protect a Player started manually or by an older CLI.
	source, err := PlayerPortFileSource(dir)
	if err != nil {
		release()
		return nil, err
	}
	if d, e := source(); e == nil && processAlive(d.Pid) {
		release()
		return nil, protocol.ErrBusy("a Pipeline Player is already running in this directory", nil)
	}
	return release, nil
}
