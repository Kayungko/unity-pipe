package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// One owned Player per batch. The private exchange directory is never reused
// across batches, even when the Player executable and bundles are identical.
type previewSession struct {
	directory string
	root      string
	player    *batchEditor
	report    previewSessionReport
	broken    bool
}

type previewSessionReport struct {
	PlayerPID      int    `json:"playerPid,omitempty"`
	PlayerExitCode *int   `json:"playerExitCode,omitempty"`
	LogFile        string `json:"logFile,omitempty"`
	Requests       int    `json:"requests"`
	Error          string `json:"error,omitempty"`
}

type previewSessionRequest struct {
	previewAnimation
	CaptureNode string `json:"captureNode,omitempty"`
	Directory   string `json:"directory"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Node        string `json:"node"`
	Slot        int    `json:"slot"`
	Image       bool   `json:"image"`
	Crop        bool   `json:"crop"`
}

func (s *previewSession) start(executable string, width, height int) error {
	var err error
	s.report.LogFile, err = reserveLog(s.directory, filepath.Join(s.directory, "player.log"))
	if err != nil {
		return err
	}
	s.root, err = os.MkdirTemp(s.directory, ".upipe-session-")
	if err != nil {
		return err
	}
	cmd := exec.Command(executable, "-batchmode", "-force-d3d11", "-logFile", s.report.LogFile,
		"-screen-width", strconv.Itoa(width), "-screen-height", strconv.Itoa(height), "-screen-fullscreen", "0",
		"-upipe-preview-session", s.root)
	cmd.Dir = s.root
	s.player, err = startScopedUnityProcess(cmd)
	if err != nil {
		return err
	}
	s.report.PlayerPID = s.player.process.Pid
	return nil
}

// Only a fully published result releases the next request. A timeout, loss of
// the Player or an incomplete exchange always ends the batch without replay.
func (s *previewSession) capture(ctx context.Context, executable string, job previewSessionRequest, out *previewResult) (string, error) {
	s.broken = true
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if s.player == nil {
		if err := s.start(executable, job.Width, job.Height); err != nil {
			return "", err
		}
	}
	out.PlayerPID, out.LogFile = s.report.PlayerPID, s.report.LogFile
	out.Stage = "player"
	if s.player.exited() {
		return "", errors.New("preview session Player exited before request")
	}
	id := s.report.Requests + 1
	dir := filepath.Join(s.root, strconv.Itoa(id))
	if err := os.Mkdir(dir, 0700); err != nil {
		return "", err
	}
	tmp := filepath.Join(dir, "request.tmp")
	if err := os.WriteFile(tmp, mustMarshal(job), 0600); err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err := os.Rename(tmp, filepath.Join(dir, "request.json")); err != nil {
		return "", err
	}
	s.report.Requests = id
	out.SessionRequest = id
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-s.player.done:
			return "", fmt.Errorf("preview session Player exited during request %d", id)
		case <-tick.C:
			if _, err := os.Stat(filepath.Join(dir, "result.json")); err == nil {
				return dir, nil
			} else if !os.IsNotExist(err) {
				return "", err
			}
		}
	}
}

func (s *previewSession) finish(ctx context.Context) error {
	var err error
	if p := s.player; p != nil {
		if !s.broken && ctx.Err() == nil {
			if p.exited() {
				err = errors.New("preview session Player exited before shutdown")
			} else if err = os.WriteFile(filepath.Join(s.root, "stop"), nil, 0600); err == nil {
				select {
				case <-p.done:
					if code := p.exitCode(); code == nil || *code != 0 {
						err = errors.New("preview session Player did not exit cleanly")
					}
				case <-ctx.Done():
				case <-time.After(5 * time.Second):
					err = errors.New("preview session Player shutdown timed out")
				}
			}
		}
		if closeErr := p.close(); closeErr != nil {
			err = errors.Join(err, closeErr)
			if !p.exited() {
				_ = p.process.Kill()
			}
		}
		select {
		case <-p.done:
			s.report.PlayerExitCode = p.exitCode()
		case <-time.After(5 * time.Second):
			return errors.Join(err, errors.New("could not reap preview session Player"))
		}
	}
	if s.root != "" {
		err = errors.Join(err, os.RemoveAll(s.root))
	}
	return err
}
