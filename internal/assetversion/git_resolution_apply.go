package assetversion

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (state resolutionState) apply(ctx context.Context, candidate []byte, mode string) (string, string, error) {
	const refused = "refused"
	lockPath := state.index + ".lock"
	indexInfo, err := os.Stat(state.index)
	if err != nil {
		return refused, "", err
	}
	lock, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, indexInfo.Mode().Perm())
	if err != nil {
		return refused, "", fmt.Errorf("could not acquire the Git index lock: %w", err)
	}
	ownsLock := true
	defer func() {
		_ = lock.Close()
		if ownsLock {
			_ = os.Remove(lockPath)
		}
	}()

	current, err := loadResolutionState(ctx, state.project, state.name)
	if err != nil || current.fingerprint != state.fingerprint {
		return refused, "", fmt.Errorf("resolution state changed before applying; run the preview again")
	}
	private, err := os.CreateTemp(filepath.Dir(state.index), "upipe-index-")
	if err != nil {
		return refused, "", err
	}
	defer os.Remove(private.Name())
	source, err := os.Open(state.index)
	if err != nil {
		_ = private.Close()
		return refused, "", err
	}
	_, copyErr := io.Copy(private, source)
	_ = source.Close()
	closeErr := private.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return refused, "", err
	}

	current, err = loadResolutionState(ctx, state.project, state.name)
	if err != nil || current.fingerprint != state.fingerprint {
		return refused, "", fmt.Errorf("resolution state changed while preparing the Git index; run the preview again")
	}
	if _, err := os.Lstat(filepath.Join(state.project, "Temp", "UnityLockfile")); !errors.Is(err, os.ErrNotExist) {
		return refused, "", fmt.Errorf("Unity holds the project lock or its status cannot be read")
	}
	if err := ctx.Err(); err != nil {
		return refused, "", err
	}
	commit := func() error {
		chmod := "--chmod=-x"
		if mode == "100755" {
			chmod = "--chmod=+x"
		}
		// Stage from the installed working file so Git records its stat data.
		// Until the last rename, only this private copy of the index is written.
		cmd := exec.CommandContext(ctx, "git", "--literal-pathspecs", "-c", "core.splitIndex=false",
			"update-index", "--add", chmod, "--", state.indexName)
		cmd.Dir = state.root
		cmd.Env = append(cmd.Environ(), "GIT_INDEX_FILE="+private.Name())
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("could not stage the resolved asset: %w: %s", err, strings.TrimSpace(string(output)))
		}
		prepared, err := os.Open(private.Name())
		if err != nil {
			return err
		}
		_, copied := io.Copy(lock, prepared)
		_ = prepared.Close()
		if err := errors.Join(copied, lock.Sync(), lock.Close()); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return os.Rename(lockPath, state.index)
	}
	status, recovery, err := installResolution(state, candidate, mode, commit)
	if status == "applied" {
		ownsLock = false // Another Git process may take the lock after our commit.
	}
	return status, recovery, err
}

func installResolution(state resolutionState, candidate []byte, mode string, commit func() error) (string, string, error) {
	asset := filepath.Join(state.project, filepath.FromSlash(state.name))
	dir := filepath.Dir(asset)
	backup, err := writeResolutionFile(dir, state.original, state.permissions)
	if err != nil {
		return "refused", "", err
	}
	preserveBackup := false
	defer func() {
		if !preserveBackup {
			_ = os.Remove(backup)
		}
	}()
	permissions := state.permissions
	if mode == "100644" {
		permissions &^= 0111
	} else {
		permissions |= permissions >> 2 & 0111
	}
	staging, err := writeResolutionFile(dir, candidate, permissions)
	if err != nil {
		return "refused", "", err
	}
	defer os.Remove(staging)
	current, _, err := readWorktreeFile(state.project, state.name)
	if err != nil || !bytes.Equal(current, state.original) {
		return "refused", "", fmt.Errorf("worktree asset changed before applying; run the preview again")
	}
	if err := os.Rename(staging, asset); err != nil {
		return "refused", "", fmt.Errorf("could not replace the worktree asset: %w", err)
	}

	if err := commit(); err != nil {
		current, _, readErr := readWorktreeFile(state.project, state.name)
		if readErr == nil && bytes.Equal(current, candidate) {
			if restoreErr := os.Rename(backup, asset); restoreErr == nil {
				return "rolled_back", "", fmt.Errorf("could not install the resolved index; the original asset was restored: %w", err)
			}
		}
		preserveBackup = true
		return "recovery_required", backup, fmt.Errorf("could not install the resolved index or restore the asset: %w", err)
	}
	return "applied", "", nil
}

func writeResolutionFile(dir string, data []byte, mode os.FileMode) (string, error) {
	file, err := os.CreateTemp(dir, ".upipe-resolve-")
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(data)
	err = errors.Join(writeErr, file.Chmod(mode), file.Sync(), file.Close())
	if err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}
