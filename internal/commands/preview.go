package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func previewPackCommand() SubCommand {
	return SubCommand{Name: "preview-pack", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe run -- preview-pack")
		asset := fs.String("asset", "", "saved Prefab, Sprite or Material path under Assets/")
		kind := fs.String("replacement-kind", "", "package a replacement: sprite or material")
		path := fs.String("output-dir", "", "new bundle directory outside the Unity project")
		confirm := fs.Bool("confirm", false, "allow packaging the asset")
		attachHelpCapture(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		if err != nil || len(rest) != 0 || *asset == "" || *path == "" || !*confirm {
			return nil, usageErr("preview-pack: --asset, --output-dir and --confirm are required")
		}
		dir, err := filepath.Abs(*path)
		if err != nil {
			return nil, usageErr("preview-pack: " + err.Error())
		}
		params := map[string]any{"asset": *asset, "output_dir": dir, "confirm": true}
		if *kind != "" {
			if *kind != "sprite" && *kind != "material" {
				return nil, usageErr("preview-pack: --replacement-kind must be sprite or material")
			}
			params["replacement_kind"] = *kind
		}
		return ExecCommand().Run(rt, []string{"pack_scene_preview", "--params", string(mustMarshal(params))})
	}}
}

type previewMetadata struct {
	Schema            int    `json:"schema"`
	Target            string `json:"target"`
	UnityVersion      string `json:"unityVersion"`
	ProjectGUID       string `json:"projectGuid"`
	ReplacementKind   string `json:"replacementKind"`
	ImageReplacement  bool   `json:"imageReplacement"`
	PreviewSession    bool   `json:"previewSession"`
	AnimationSampling bool   `json:"animationSampling"`
	PrefabNodeCapture bool   `json:"prefabNodeCapture"`
}

type previewAnimation struct {
	Clip string   `json:"clip,omitempty"`
	Time *float64 `json:"time,omitempty"`
}

func (a previewAnimation) validate(node string) error {
	if a.Clip == "" && a.Time == nil {
		return nil
	}
	if node != "" || strings.TrimSpace(a.Clip) == "" || a.Time == nil ||
		math.IsNaN(*a.Time) || *a.Time < 0 || *a.Time > math.MaxFloat32 {
		return errors.New("animation sampling requires both clip and a finite nonnegative time in seconds on a Prefab without a replacement node")
	}
	return nil
}

type previewSample struct {
	Clip   string  `json:"clip"`
	Time   float32 `json:"time"`
	Length float32 `json:"clipLength"`
}

type previewReplacement struct {
	previewAnimation
	CaptureNode  string
	Node         string
	BeforePath   string
	MaterialSlot int
	Image        bool
	CropToNode   bool
}

type previewCrop struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type previewNodeCapture struct {
	Path      string      `json:"path"`
	ImagePath string      `json:"imagePath"`
	Bounds    previewCrop `json:"bounds"`
}

type previewResult struct {
	NodeCapture     *previewNodeCapture `json:"nodeCapture,omitempty"`
	LogFile         string              `json:"logFile,omitempty"`
	Stage           string              `json:"stage"`
	PlayerPID       int                 `json:"playerPid,omitempty"`
	SessionRequest  int                 `json:"sessionRequest,omitempty"`
	PlayerExitCode  *int                `json:"playerExitCode,omitempty"`
	ImagePath       string              `json:"imagePath,omitempty"`
	BeforeImagePath string              `json:"beforeImagePath,omitempty"`
	Crop            *previewCrop        `json:"crop,omitempty"`
	Sample          *previewSample      `json:"sample,omitempty"`
	Result          json.RawMessage     `json:"result,omitempty"`
}

func PreviewCommand() SubCommand {
	return SubCommand{
		Name: "preview", NoRuntime: true,
		Synopsis: "render a Prefab or preview a scene replacement in a dedicated Windows Development Player",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe preview")
			executable := fs.String("player-exe", "", "dedicated preview Player executable")
			bundle := fs.String("bundle-dir", "", "directory returned by run -- preview-pack")
			image := fs.String("output-path", "", "new PNG path")
			clip := fs.String("clip", "", "exact animation clip name on a Prefab (requires --time)")
			seconds := fs.Float64("time", 0, "sample time in seconds from zero through the clip duration (requires --clip)")
			node := fs.String("node", "", "absolute scene hierarchy path for replacement (e.g. /Stage/Target)")
			captureNode := fs.String("capture-node", "", "also save a Prefab UI node (e.g. /Panel/Title) as <output-stem>.node.png")
			before := fs.String("before-path", "", "new PNG path for the scene before replacement")
			slot := fs.Int("material-slot", 0, "zero-based Renderer material slot")
			component := fs.String("component", "", "use image to target a UGUI Image")
			cropToNode := fs.Bool("crop-to-node", false, "crop both replacement images to the UGUI Image bounds")
			width := fs.Int("width", 768, "PNG width in pixels (64–4096)")
			height := fs.Int("height", 768, "PNG height in pixels (64–4096)")
			log := fs.String("log-file", "", "new Player log path (default: <output-path>.player.log)")
			attachShared(fs, rt.Opts)
			rest, err := parseArgs(fs, args)
			if err != nil || len(rest) != 0 || *executable == "" || *bundle == "" || *image == "" ||
				rt.Opts.Timeout < 0 || rt.Opts.ProjectPath != "" || rt.Opts.PlayerPath != "" {
				return nil, usageErr("preview: --player-exe, --bundle-dir and --output-path are required")
			}
			if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
				return nil, usageErr("preview: Windows x64 is required")
			}
			if !validPreviewSize(*width, *height) {
				return nil, usageErr("preview: width and height must be between 64 and 4096")
			}
			if (*node == "") != (*before == "") || *slot < 0 || (*node == "" && *slot != 0) ||
				(*node != "" && !validPreviewNode(*node)) {
				return nil, usageErr("preview: use an absolute --node with --before-path and a nonnegative material slot")
			}
			if *component != "" && (*component != "image" || *node == "" || *slot != 0) {
				return nil, usageErr("preview: --component image requires --node and does not use a material slot")
			}
			if *cropToNode && *component != "image" {
				return nil, usageErr("preview: --crop-to-node requires --component image")
			}
			replacement := previewReplacement{Node: *node, BeforePath: *before, MaterialSlot: *slot, Image: *component == "image", CropToNode: *cropToNode}
			replacement.Clip = *clip
			replacement.CaptureNode = *captureNode
			if err := validateCaptureNode(*captureNode, *node); err != nil {
				return nil, usageErr("preview: " + err.Error())
			}
			clipSet := false
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "clip" {
					clipSet = true
				}
				if f.Name == "time" {
					replacement.Time = seconds
				}
			})
			if clipSet && *clip == "" {
				return nil, usageErr("preview: --clip cannot be empty")
			}
			if err := replacement.previewAnimation.validate(*node); err != nil {
				return nil, usageErr("preview: " + err.Error())
			}
			return renderPreview(*executable, *bundle, *image, *log, *width, *height, rt.Opts.Timeout, replacement)
		},
	}
}

func validPreviewSize(width, height int) bool {
	return width >= 64 && width <= 4096 && height >= 64 && height <= 4096
}

func validateCaptureNode(path, replacement string) error {
	if path != "" && (!validPreviewNode(path) || replacement != "") {
		return errors.New("captureNode needs a Prefab path such as /Panel/Title without a replacement node")
	}
	return nil
}

func validPreviewNode(node string) bool {
	return strings.HasPrefix(node, "/") && !strings.HasSuffix(node, "/") && !strings.Contains(node, "//")
}

func readPreviewMetadata(path string) (previewMetadata, error) {
	var metadata previewMetadata
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &metadata)
	}
	if err == nil && (metadata.Schema != 1 || metadata.Target != "StandaloneWindows64" ||
		metadata.UnityVersion == "" || metadata.ProjectGUID == "") {
		err = errors.New("expected Windows x64 preview metadata (schema 1)")
	}
	return metadata, err
}

func renderPreview(executable, bundle, image, log string, width, height int, budget time.Duration, replacement previewReplacement) (any, error) {
	signalled, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result, err := renderPreviewInContext(signalled, executable, bundle, image, log, width, height, budget, replacement, nil)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func renderPreviewInContext(parent context.Context, executable, bundle, image, log string, width, height int, budget time.Duration, replacement previewReplacement, session *previewSession) (previewResult, error) {
	out := previewResult{Stage: "validate"}
	failed := func(message string) (previewResult, error) {
		e := batchErr("ScenePreviewFailed", message)
		e.Data = out
		return out, e
	}
	executable, err := filepath.Abs(executable)
	if err != nil || !strings.EqualFold(filepath.Ext(executable), ".exe") {
		return out, usageErr("preview: expected a valid .exe path")
	}
	bundle, err = filepath.Abs(bundle)
	if err != nil {
		return out, usageErr("preview: invalid bundle path")
	}
	image, err = filepath.Abs(image)
	if err != nil || !strings.EqualFold(filepath.Ext(image), ".png") {
		return out, usageErr("preview: expected a valid .png output path")
	}
	host, err := readPreviewMetadata(executable + ".scene-preview.json")
	if err != nil {
		return failed("could not read dedicated preview Player metadata: " + err.Error())
	}
	if session != nil && !host.PreviewSession {
		session.broken = true
		return failed("preview Player does not support --reuse-player; rebuild it with Pipeline 0.6.0-2022.48 or later")
	}
	if replacement.Time != nil && !host.AnimationSampling {
		return failed("preview Player does not support animation sampling; rebuild it with Pipeline 0.6.0-2022.49 or later")
	}
	pack, err := readPreviewMetadata(filepath.Join(bundle, "preview-package.json"))
	if err != nil {
		return failed("could not read preview package metadata: " + err.Error())
	}
	if host.Target != pack.Target || host.UnityVersion != pack.UnityVersion || host.ProjectGUID != pack.ProjectGUID {
		return failed("preview Player and package differ in target, Unity version or project")
	}
	if replacement.Image && !host.ImageReplacement {
		return failed("preview Player does not advertise UGUI Image replacement; build it with UGUI and the current Pipeline package")
	}
	if (pack.ReplacementKind == "") != (replacement.Node == "") {
		return failed("a scene replacement requires a Sprite or Material bundle and a target node")
	}
	switch pack.ReplacementKind {
	case "", "material":
	case "sprite":
		if replacement.MaterialSlot != 0 {
			return out, usageErr("preview: material slots only apply to Material replacement")
		}
	default:
		return failed("unknown replacement kind in the preview package")
	}
	if _, err := os.Lstat(image); !os.IsNotExist(err) {
		return failed("PNG output path must be new")
	}
	if log == "" {
		log = image + ".player.log"
	}
	var nodeImage string
	if replacement.CaptureNode != "" {
		if !host.PrefabNodeCapture {
			return failed("preview Player does not support Prefab node capture; rebuild it with Pipeline 0.6.0-2022.50 or later")
		}
		nodeImage = strings.TrimSuffix(image, filepath.Ext(image)) + ".node.png"
		logPath, err := filepath.Abs(log)
		if err != nil || strings.EqualFold(logPath, nodeImage) || strings.EqualFold(logPath, image) {
			return out, usageErr("preview: the Player log needs a separate path")
		}
		if _, err := os.Lstat(nodeImage); !os.IsNotExist(err) {
			return failed("node PNG output path must be new")
		}
	}
	if replacement.Node != "" {
		before, err := filepath.Abs(replacement.BeforePath)
		if err != nil || !strings.EqualFold(filepath.Ext(before), ".png") || strings.EqualFold(before, image) {
			return out, usageErr("preview: --before-path must be a distinct .png path")
		}
		logPath, err := filepath.Abs(log)
		if err == nil && (strings.EqualFold(logPath, before) || strings.EqualFold(logPath, image)) {
			return out, usageErr("preview: the Player log needs a separate path")
		}
		if _, err := os.Lstat(before); !os.IsNotExist(err) {
			return failed("before PNG output path must be new")
		}
		replacement.BeforePath = before
	}
	if budget == 0 {
		budget = time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	var staging string
	var code int
	out.Stage = "startup"
	job := previewSessionRequest{
		Directory: bundle, Width: width, Height: height, Node: replacement.Node,
		Slot: replacement.MaterialSlot, Image: replacement.Image, Crop: replacement.CropToNode,
		previewAnimation: replacement.previewAnimation,
		CaptureNode:      replacement.CaptureNode,
	}
	if session != nil {
		staging, err = session.capture(ctx, executable, job, &out)
		if err != nil && ctx.Err() == nil {
			return failed("preview session: " + err.Error())
		}
	} else {
		out.LogFile, err = reserveLog(filepath.Dir(image), log)
		if err != nil {
			return failed("could not reserve the Player log: " + err.Error())
		}

		staging, err = os.MkdirTemp(filepath.Dir(image), ".upipe-preview-")
		if err != nil {
			return failed("could not create staging directory: " + err.Error())
		}
		defer os.RemoveAll(staging)
		if replacement.Time != nil || replacement.CaptureNode != "" {
			if err := os.WriteFile(filepath.Join(staging, "request.json"), mustMarshal(job), 0600); err != nil {
				return failed("could not stage preview request: " + err.Error())
			}
		}

		imageWidth, imageHeight := strconv.Itoa(width), strconv.Itoa(height)
		playerArgs := []string{"-batchmode", "-force-d3d11", "-logFile", out.LogFile,
			"-screen-width", imageWidth, "-screen-height", imageHeight, "-screen-fullscreen", "0",
			"-upipe-scene-preview", bundle, staging, imageWidth, imageHeight}
		if replacement.Node != "" {
			playerArgs = append(playerArgs, replacement.Node, strconv.Itoa(replacement.MaterialSlot))
			if replacement.Image {
				playerArgs = append(playerArgs, "image")
				if replacement.CropToNode {
					playerArgs = append(playerArgs, "crop")
				}
			}
		}
		cmd := exec.Command(executable, playerArgs...)
		cmd.Dir = staging
		scope, err := startScopedEditor(cmd)
		if err != nil {
			return failed("could not start the preview Player: " + err.Error())
		}
		out.PlayerPID = cmd.Process.Pid
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err = <-done:
			if closeErr := scope.close(); closeErr != nil {
				return failed("could not release the preview Player process scope: " + closeErr.Error())
			}
		case <-ctx.Done():
			if closeErr := scope.close(); closeErr != nil {
				_ = cmd.Process.Kill()
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				return failed("could not reap the preview Player")
			}
		}
		code = cmd.ProcessState.ExitCode()
		out.PlayerExitCode = &code
		out.Stage = "player"
	}
	if ctx.Err() != nil {
		e := protocol.ErrJobCancelled("preview Player cancelled")
		if ctx.Err() == context.DeadlineExceeded {
			e = protocol.ErrTimeout("preview Player timed out")
			e.Retryable = false
		}
		e.Data = out
		return out, e
	}

	data, readErr := os.ReadFile(filepath.Join(staging, "result.json"))
	var receipt struct {
		Clip            string   `json:"clip"`
		Time            *float32 `json:"time"`
		Length          *float32 `json:"clipLength"`
		Success         bool     `json:"success"`
		Message         string   `json:"message"`
		Stage           string   `json:"stage"`
		Node            string   `json:"node"`
		ReplacementKind string   `json:"replacementKind"`
		Component       string   `json:"component"`
	}
	if readErr != nil || json.Unmarshal(data, &receipt) != nil || receipt.Stage == "" {
		return failed("preview Player did not return a valid result; check the Player log")
	}
	out.Result, out.Stage = data, receipt.Stage
	if session != nil {
		session.broken = receipt.Stage == "cleanup"
		defer os.RemoveAll(staging)
	}
	if !receipt.Success {
		return failed(receipt.Message)
	}
	if err != nil || code != 0 || receipt.Stage != "completed" {
		return failed("preview Player did not complete cleanly")
	}
	if receipt.Node != replacement.Node || receipt.ReplacementKind != pack.ReplacementKind ||
		(replacement.Image && receipt.Component != "Image") {
		return failed("preview result differs from the requested replacement; rebuild the preview Player")
	}
	if replacement.Time != nil {
		if receipt.Clip != replacement.Clip || receipt.Time == nil || receipt.Length == nil ||
			*receipt.Time != float32(*replacement.Time) || *receipt.Time > *receipt.Length {
			return failed("preview Player did not confirm the requested animation sample")
		}
		out.Sample = &previewSample{Clip: receipt.Clip, Time: *receipt.Time, Length: *receipt.Length}
	}
	out.Stage = "output"
	pngWidth, pngHeight := width, height
	if replacement.CropToNode {
		crop, err := readPreviewCrop(staging, width, height)
		if err != nil {
			return failed(err.Error())
		}
		out.Crop = &crop
		pngWidth, pngHeight = crop.Width, crop.Height
	}
	pixels, err := readPreviewPNG(staging, "preview.png", pngWidth, pngHeight)
	if err != nil {
		return failed(err.Error())
	}
	if replacement.Node != "" {
		before, err := readPreviewPNG(staging, "before.png", pngWidth, pngHeight)
		if err != nil {
			return failed(err.Error())
		}
		if err := writePreviewPNG(replacement.BeforePath, before); err != nil {
			return failed(err.Error())
		}
	}
	if nodeImage != "" {
		bounds, err := readPreviewCrop(staging, width, height)
		if err != nil {
			return failed(err.Error())
		}
		nodePixels, err := readPreviewPNG(staging, "node.png", bounds.Width, bounds.Height)
		if err != nil {
			return failed(err.Error())
		}
		if err := writePreviewPNG(nodeImage, nodePixels); err != nil {
			return failed(err.Error())
		}
		out.NodeCapture = &previewNodeCapture{Path: replacement.CaptureNode, ImagePath: nodeImage, Bounds: bounds}
	}
	if err := writePreviewPNG(image, pixels); err != nil {
		if nodeImage != "" {
			err = errors.Join(err, os.Remove(nodeImage))
			out.NodeCapture = nil
		}
		if replacement.Node != "" {
			err = errors.Join(err, os.Remove(replacement.BeforePath))
		}
		return failed(err.Error())
	}
	out.ImagePath, out.BeforeImagePath, out.Stage = image, replacement.BeforePath, "completed"
	return out, nil
}

func readPreviewCrop(directory string, width, height int) (previewCrop, error) {
	data, err := os.ReadFile(filepath.Join(directory, "crop.json"))
	if err != nil {
		return previewCrop{}, fmt.Errorf("preview Player did not report a UGUI crop; rebuild the preview Player")
	}
	var crop previewCrop
	if json.Unmarshal(data, &crop) != nil || crop.X < 0 || crop.Y < 0 || crop.Width < 1 || crop.Height < 1 ||
		crop.X > width-crop.Width || crop.Y > height-crop.Height {
		return previewCrop{}, fmt.Errorf("preview Player reported a crop outside the rendered frame")
	}
	return crop, nil
}

func readPreviewPNG(staging, name string, width, height int) ([]byte, error) {
	pixels, err := os.ReadFile(filepath.Join(staging, name))
	if err != nil {
		return nil, fmt.Errorf("preview Player did not produce %s: %w", name, err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(pixels))
	if err != nil {
		return nil, fmt.Errorf("preview Player produced an invalid PNG: %s", name)
	}
	if config.Width != width || config.Height != height {
		return nil, fmt.Errorf("Player produced %s at %dx%d instead of %dx%d; rebuild the preview Player",
			name, config.Width, config.Height, width, height)
	}
	return pixels, nil
}

func writePreviewPNG(path string, pixels []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("could not create the PNG: %w", err)
	}
	_, writeErr := file.Write(pixels)
	if err = errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("could not save the PNG: %w", errors.Join(err, os.Remove(path)))
	}
	return nil
}
