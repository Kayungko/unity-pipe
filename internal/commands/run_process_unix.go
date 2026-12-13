//go:build !windows

package commands

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// IL2CPP Player launch is Windows-only.
func reservePlayerDirectory(string) (func(), error) {
	return nil, errors.New("Player launch requires Windows x64")
}

func startScreenPlayer(path, dir string) (*batchEditor, error) {
	return nil, os.ErrInvalid
}

func startScopedEditor(cmd *exec.Cmd) (editorScope, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return editorScope{}, err
	}
	return editorScope{
		close: func() error {
			err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			if errors.Is(err, syscall.ESRCH) {
				return nil
			}
			return err
		},
		detach: func() error { return nil },
	}, nil
}

func tryEditorFileLock(path string, create bool) (func() error, bool, error) {
	mode := os.O_RDONLY
	if create {
		mode = os.O_CREATE | os.O_RDWR
	}
	file, err := os.OpenFile(path, mode, 0o600)
	if !create && errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, true, nil
		}
		return nil, false, err
	}
	return file.Close, false, nil
}

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
