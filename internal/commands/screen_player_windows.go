package commands

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32Screen        = syscall.NewLazyDLL("user32.dll")
	createPlayerDesktop = user32Screen.NewProc("CreateDesktopW")
	closePlayerDesktop  = user32Screen.NewProc("CloseDesktop")
	resumePlayerThread  = kernel32.NewProc("ResumeThread")
)

// A hidden or batchmode window can keep ticking without presenting a frame.
// Give this Player a normal window on its own desktop. Never switch desktops.
func startScreenPlayer(path, dir string) (*batchEditor, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	name, err := syscall.UTF16PtrFromString(fmt.Sprintf("upipe-%x", id))
	if err != nil {
		return nil, err
	}
	const desktopAccess = 0x0001 | 0x0002 | 0x0040 | 0x0080 // read/create window/enumerate/write
	desk, _, e := createPlayerDesktop.Call(uintptr(unsafe.Pointer(name)), 0, 0, 0, desktopAccess, 0)
	if desk == 0 {
		return nil, fmt.Errorf("create Player desktop: %w", e)
	}
	launched := false
	defer func() {
		if !launched {
			closePlayerDesktop.Call(desk)
		}
	}()
	job, scope, err := newUnityJob()
	if err != nil {
		return nil, err
	}
	defer func() {
		if !launched {
			_ = scope.close()
		}
	}()
	args := []string{path, "-force-d3d11", "-screen-fullscreen", "0", "-screen-width", "640", "-screen-height", "480", "-logFile", filepath.Join(dir, "player.log")}
	for i, arg := range args {
		args[i] = syscall.EscapeArg(arg)
	}
	line, err := syscall.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return nil, err
	}
	cwd, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	exe, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	si := syscall.StartupInfo{Desktop: name}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi syscall.ProcessInformation
	const createSuspended = 4
	if err = syscall.CreateProcess(exe, line, nil, nil, false, createSuspended|syscall.CREATE_NEW_PROCESS_GROUP, nil, cwd, &si, &pi); err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(pi.Thread)
	defer syscall.CloseHandle(pi.Process)
	defer func() {
		if !launched {
			_ = syscall.TerminateProcess(pi.Process, 1)
			_, _ = syscall.WaitForSingleObject(pi.Process, 5000)
		}
	}()
	if ok, _, e := assignEditorJob.Call(job, uintptr(pi.Process)); ok == 0 {
		return nil, fmt.Errorf("assign Player job: %w", e)
	}
	process, err := os.FindProcess(int(pi.ProcessId))
	if err != nil {
		return nil, err
	}
	if n, _, e := resumePlayerThread.Call(uintptr(pi.Thread)); uint32(n) == 0xffffffff {
		_ = process.Release()
		return nil, fmt.Errorf("resume Player: %w", e)
	}
	launched = true
	p := &batchEditor{process: process, done: make(chan struct{}), editorScope: scope}
	go func() {
		p.state, _ = process.Wait()
		closePlayerDesktop.Call(desk)
		close(p.done)
	}()
	return p, nil
}
