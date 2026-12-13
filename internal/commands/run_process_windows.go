package commands

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	createEditorJob    = kernel32.NewProc("CreateJobObjectW")
	configureEditorJob = kernel32.NewProc("SetInformationJobObject")
	assignEditorJob    = kernel32.NewProc("AssignProcessToJobObject")
)

type editorJobBasicLimits struct {
	ProcessTime, JobTime int64
	Flags                uint32
	Min, Max             uintptr
	ActiveProcessLimit   uint32
	Affinity             uintptr
	Priority, Scheduling uint32
}

type editorJobLimits struct {
	Basic                    editorJobBasicLimits
	IO                       [6]uint64
	ProcessMemory, JobMemory uintptr
	PeakProcess, PeakJob     uintptr
}

func newUnityJob() (uintptr, editorScope, error) {
	handle, _, callErr := createEditorJob.Call(0, 0)
	if handle == 0 {
		return 0, editorScope{}, fmt.Errorf("create Editor job object: %w", callErr)
	}
	closeJob := func() error { return syscall.CloseHandle(syscall.Handle(handle)) }
	const extendedLimitsClass = 9
	const killOnJobClose = 0x2000
	limits := editorJobLimits{Basic: editorJobBasicLimits{Flags: killOnJobClose}}
	ok, _, callErr := configureEditorJob.Call(handle, extendedLimitsClass, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	if ok == 0 {
		_ = closeJob()
		return 0, editorScope{}, fmt.Errorf("configure Editor job object: %w", callErr)
	}
	return handle, editorScope{
		close: closeJob,
		detach: func() error {
			// A successful open leaves Unity and its children running after upipe exits.
			limits.Basic.Flags = 0
			ok, _, err := configureEditorJob.Call(handle, extendedLimitsClass, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
			if ok == 0 {
				return fmt.Errorf("detach Unity job object: %w", err)
			}
			return closeJob()
		},
	}, nil
}

func startScopedEditor(cmd *exec.Cmd) (editorScope, error) {
	handle, scope, err := newUnityJob()
	if err != nil {
		return editorScope{}, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		_ = scope.close()
		return editorScope{}, err
	}
	const processSetQuota = 0x0100
	process, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE|processSetQuota, false, uint32(cmd.Process.Pid))
	if err == nil {
		ok, _, callErr := assignEditorJob.Call(handle, uintptr(process))
		_ = syscall.CloseHandle(process)
		if ok == 0 {
			err = callErr
		}
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = scope.close()
		return editorScope{}, fmt.Errorf("assign Unity process to its job object: %w", err)
	}
	return scope, nil
}

func tryEditorFileLock(path string, create bool) (func() error, bool, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, false, err
	}
	mode := uint32(syscall.OPEN_EXISTING)
	access := uint32(syscall.GENERIC_READ)
	if create {
		mode = syscall.OPEN_ALWAYS
		access |= syscall.GENERIC_WRITE
	}
	handle, err := syscall.CreateFile(name, access, 0, nil, mode, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	const sharingViolation, lockViolation = syscall.Errno(32), syscall.Errno(33)
	if err == sharingViolation || err == lockViolation {
		return nil, true, nil
	}
	if !create && os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return func() error { return syscall.CloseHandle(handle) }, false, nil
}

func processAlive(pid int) bool {
	const processQueryLimitedInformation = 0x1000
	const stillActive = 259
	handle, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return err == syscall.ERROR_ACCESS_DENIED
	}
	defer syscall.CloseHandle(handle)
	var code uint32
	return syscall.GetExitCodeProcess(handle, &code) == nil && code == stillActive
}
