package commands

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

const (
	buildRunWidth  = 640
	buildRunHeight = 480
)

type buildRunResult struct {
	Stage          string             `json:"stage"`
	Config         string             `json:"config,omitempty"`
	OutputDir      string             `json:"outputDirectory"`
	Build          any                `json:"build,omitempty"`
	PlayerPath     string             `json:"playerPath,omitempty"`
	PlayerLog      string             `json:"playerLog,omitempty"`
	PlayerPID      int                `json:"playerPid,omitempty"`
	PlayerExitCode *int               `json:"playerExitCode,omitempty"`
	Screenshot     string             `json:"screenshot,omitempty"`
	Frame          *buildRunFrame     `json:"frame,omitempty"`
	Readiness      *buildRunReadiness `json:"readiness,omitempty"`
}

type buildRunReadiness struct {
	WaitForScene string `json:"waitForScene,omitempty"`
	SettleFrames int    `json:"settleFrames,omitempty"`
}

type buildRunFrame struct {
	Scene           string `json:"scene"`
	Frame           int    `json:"frame"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	SceneReadyFrame *int   `json:"sceneReadyFrame,omitempty"`
}

func BuildRunCommand() SubCommand {
	return SubCommand{
		Name:     "build-run",
		Synopsis: "build a Windows Development Player and capture its startup frame: upipe build-run --unity PATH --project-path DIR --config NAME --output-dir DIR",
		Run: func(rt *Runtime, argv []string) (any, error) {
			flags := newFlagSet("upipe build-run")
			unity := flags.String("unity", "", "path to the Unity Editor executable")
			config := flags.String("config", "", "Windows Development build in .upipe/builds.json")
			output := flags.String("output-dir", "", "new directory for Editor and Player logs and the startup screenshot")
			playerTimeout := flags.Duration("player-timeout", time.Minute, "budget for Player launch, screenshot and exit")
			readiness := attachBuildRunReadiness(flags)
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, argv)
			if err != nil {
				return nil, usageErr("build-run: " + err.Error())
			}
			if len(rest) != 0 || *unity == "" || *config == "" || *output == "" || rt.Opts.ProjectPath == "" {
				return nil, usageErr("build-run: --unity, --project-path, --config and --output-dir are required")
			}
			if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
				return nil, usageErr("build-run: Windows x64 host required")
			}
			if *playerTimeout <= 0 || rt.Opts.Timeout < 0 {
				return nil, usageErr("build-run: --player-timeout must be positive and --timeout must be non-negative")
			}
			if err := readiness.validate(); err != nil {
				return nil, usageErr("build-run: " + err.Error())
			}
			if _, err := os.Stat(filepath.Join(rt.ProjectPath, "ProjectSettings", "ProjectVersion.txt")); err != nil {
				return nil, usageErr("build-run: --project-path must contain a Unity project")
			}
			build, err := loadNamedBuild(rt.ProjectPath, *config)
			if err != nil {
				return nil, usageErr("build-run: " + err.Error())
			}
			if err := validateBuildRunConfig(build); err != nil {
				return nil, usageErr("build-run: " + err.Error())
			}
			directory, err := filepath.Abs(*output)
			if err != nil {
				return nil, usageErr("build-run: invalid --output-dir: " + err.Error())
			}
			if err := os.Mkdir(directory, 0755); err != nil {
				return nil, usageErr("build-run: cannot create --output-dir: " + err.Error())
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			result := buildRunResult{Stage: "build", Config: *config, OutputDir: directory}
			if *readiness != (buildRunReadiness{}) {
				result.Readiness = readiness
			}
			return runBuiltPlayer(ctx, rt, *unity, build, result, *playerTimeout)
		},
	}
}

func attachBuildRunReadiness(flags *flag.FlagSet) *buildRunReadiness {
	readiness := &buildRunReadiness{}
	flags.StringVar(&readiness.WaitForScene, "wait-for-scene", "", "wait for this Unity scene asset path to become active")
	flags.IntVar(&readiness.SettleFrames, "settle-frames", 0, "additional frames the scene must remain active before capture")
	return readiness
}

func (r buildRunReadiness) validate() error {
	if r.SettleFrames < 0 || r.SettleFrames > 1<<31-1 {
		return fmt.Errorf("--settle-frames must be between 0 and 2147483647")
	}
	if r.WaitForScene != "" {
		scene := r.WaitForScene
		if !(strings.HasPrefix(scene, "Assets/") || strings.HasPrefix(scene, "Packages/")) ||
			path.Clean(scene) != scene || strings.ContainsAny(scene, "\\:\x00\r\n") || !strings.EqualFold(path.Ext(scene), ".unity") {
			return fmt.Errorf("--wait-for-scene requires a project-relative Unity scene path such as Assets/Scenes/Main.unity")
		}
	}
	return nil
}

func validateBuildRunConfig(build namedBuild) error {
	if !strings.EqualFold(build.Target, "StandaloneWindows64") || !strings.EqualFold(filepath.Ext(build.OutputPath), ".exe") {
		return fmt.Errorf("configuration must build StandaloneWindows64 to an .exe")
	}
	development := false
	for _, name := range build.Options {
		name = strings.TrimSpace(name)
		if strings.EqualFold(name, "AutoRunPlayer") {
			return fmt.Errorf("remove AutoRunPlayer from the configuration; build-run launches the Player after the Editor exits")
		}
		development = development || strings.EqualFold(name, "Development")
	}
	if !development {
		return fmt.Errorf("configuration must contain Development in its options")
	}
	return nil
}

func runBuiltPlayer(ctx context.Context, rt *Runtime, unity string, build namedBuild, result buildRunResult, budget time.Duration) (data any, err error) {
	defer func() {
		if err != nil {
			failure := *protocol.AsUpipeError(err)
			failure.Data = result
			err = &failure
		} else {
			data = result
		}
	}()
	args := []string{"--confirm", "--target=" + build.Target, "--output-path=" + build.OutputPath}
	for _, scene := range build.Scenes {
		args = append(args, "--scene="+scene)
	}
	for _, option := range build.Options {
		args = append(args, "--option="+option)
	}
	batch, err := runBatchEditorContext(ctx, rt, unity, filepath.Join(result.OutputDir, "editor.log"), BuildCommand(), args, nil)
	if err != nil {
		result.Build = protocol.AsUpipeError(err).Data
		return nil, err
	}
	result.Build = batch
	result.Stage = "player"
	report, ok := batch.(batchRunResult)
	if !ok {
		return nil, protocol.ErrProtocol("build-run: missing temporary Editor build report")
	}
	raw, ok := report.Result.(json.RawMessage)
	var built struct {
		OutputPath string `json:"outputPath"`
	}
	if !ok || json.Unmarshal(raw, &built) != nil || built.OutputPath == "" {
		return nil, protocol.ErrProtocol("build-run: successful build did not report its output path")
	}
	executable := built.OutputPath
	if !filepath.IsAbs(executable) {
		executable = filepath.Join(rt.ProjectPath, executable)
	}
	expected := build.OutputPath
	if !filepath.IsAbs(expected) {
		expected = filepath.Join(rt.ProjectPath, expected)
	}
	if !strings.EqualFold(filepath.Clean(executable), filepath.Clean(expected)) {
		return nil, protocol.ErrProtocol("build-run: reported executable differs from the configuration output")
	}
	result.PlayerPath = executable
	return nil, captureBuiltPlayer(ctx, &result, budget)
}

func captureBuiltPlayer(parent context.Context, result *buildRunResult, budget time.Duration) error {
	release, err := reservePlayerDirectory(filepath.Dir(result.PlayerPath))
	if err != nil {
		return err
	}
	defer release()
	log, err := reserveLog(result.OutputDir, filepath.Join(result.OutputDir, "player.log"))
	if err != nil {
		return batchErr("PlayerLogFailed", err.Error())
	}
	result.PlayerLog = log
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	if ctx.Err() != nil {
		return buildRunPlayerContextError(ctx.Err())
	}
	args := []string{"-batchmode", "-force-d3d11", "-logFile", log,
		"-screen-width", strconv.Itoa(buildRunWidth), "-screen-height", strconv.Itoa(buildRunHeight), "-screen-fullscreen", "0",
		"-upipe-build-run", result.OutputDir}
	if result.Readiness != nil {
		options, err := json.Marshal(result.Readiness)
		if err != nil {
			return protocol.ErrProtocol("build-run: could not encode Player readiness options")
		}
		args = append(args, "-upipe-build-run-readiness", string(options))
	}
	cmd := exec.Command(result.PlayerPath, args...)
	cmd.Dir = result.OutputDir
	player, err := startScopedUnityProcess(cmd)
	if err != nil {
		return batchErr("PlayerStartupFailed", "could not start the built Player: "+err.Error())
	}
	result.PlayerPID = player.process.Pid

	select {
	case <-player.done:
		if err := player.close(); err != nil {
			return batchErr("PlayerShutdownFailed", err.Error())
		}
	case <-ctx.Done():
		if err := player.close(); err != nil {
			_ = player.process.Kill()
		}
		select {
		case <-player.done:
		case <-time.After(5 * time.Second):
			return batchErr("PlayerShutdownFailed", "could not reap the Player")
		}
	}
	result.PlayerExitCode = player.exitCode()
	if ctx.Err() != nil {
		return buildRunPlayerContextError(ctx.Err())
	}
	if result.PlayerExitCode == nil || *result.PlayerExitCode != 0 {
		return batchErr("PlayerFailed", "built Player exited with an error; see the Player log")
	}
	frame, err := readBuildRunFrame(result.OutputDir, result.Readiness)
	if err != nil {
		return batchErr("PlayerCaptureFailed", err.Error())
	}
	result.Frame = &frame
	result.Screenshot = filepath.Join(result.OutputDir, "frame.png")
	result.Stage = "completed"
	return nil
}

func buildRunPlayerContextError(err error) error {
	if err == context.DeadlineExceeded {
		failure := protocol.ErrTimeout("built Player startup capture timed out")
		failure.Retryable = false
		return failure
	}
	return protocol.ErrJobCancelled("built Player startup capture cancelled")
}

func readBuildRunFrame(directory string, readiness *buildRunReadiness) (buildRunFrame, error) {
	var frame buildRunFrame
	data, err := os.ReadFile(filepath.Join(directory, "player-result.json"))
	if err != nil {
		return frame, fmt.Errorf("Player exited without a startup frame receipt; install the compatible Pipeline package and check the Player log")
	}
	if err := json.Unmarshal(data, &frame); err != nil || frame.Scene == "" || frame.Width != buildRunWidth || frame.Height != buildRunHeight {
		return frame, fmt.Errorf("Player returned an invalid startup frame receipt")
	}
	if readiness != nil {
		if frame.SceneReadyFrame == nil {
			return frame, fmt.Errorf("Player did not report scene readiness; rebuild with the compatible Pipeline package")
		}
		if *frame.SceneReadyFrame < 0 || frame.Frame < *frame.SceneReadyFrame ||
			frame.Frame-*frame.SceneReadyFrame < readiness.SettleFrames ||
			(readiness.WaitForScene != "" && !strings.EqualFold(readiness.WaitForScene, frame.Scene)) {
			return frame, fmt.Errorf("Player captured a frame before reaching the requested scene readiness")
		}
	}
	f, err := os.Open(filepath.Join(directory, "frame.png"))
	if err != nil {
		return frame, fmt.Errorf("Player did not write frame.png: %w", err)
	}
	defer f.Close()
	pic, err := png.Decode(f)
	if err != nil || pic.Bounds().Dx() != frame.Width || pic.Bounds().Dy() != frame.Height {
		return frame, fmt.Errorf("Player returned an invalid startup PNG")
	}
	return frame, nil
}
