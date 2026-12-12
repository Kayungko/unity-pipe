using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Threading;
using Unity.Pipeline;
using Unity.Pipeline.Commands;
using Unity.Pipeline.Runtime.Telemetry;
using UnityEngine;
using UnityEngine.Profiling;
using UnityEngine.Rendering;
using Unity.Profiling.Memory;

namespace Unity.Pipeline.Runtime.Commands
{
    static class RuntimeScreenshotCommand
    {
        [CliCommand("runtime_screenshot", "Read the composited development Player screen as an inline PNG, including overlay UI.",
            RuntimeOnly = true, MainThreadRequired = true, Effect = CommandEffect.Stateful, Tags = new[] { "capture" })]
        public static async System.Threading.Tasks.Task<PipelineCommandResult> Capture(
            [CliArg("allow_rerender", "Allow an empty screen to be re-rendered with one full-screen Built-in camera or URP Base stack and temporary Overlay bindings.")] bool allowRerender = false)
        {
            var driver = RuntimePipelineBootstrap.Instance;
            if (Application.isEditor || !Debug.isDebugBuild || !driver || !driver.isActiveAndEnabled ||
                SystemInfo.graphicsDeviceType == UnityEngine.Rendering.GraphicsDeviceType.Null)
                return PipelineCommandResult.Fail("A development Player with a rendering device and runtime driver is required.");

            var pending = new System.Threading.Tasks.TaskCompletionSource<PipelineCommandResult>();
            var routine = driver.StartCoroutine(ReadFrame(pending, allowRerender));
            if (await System.Threading.Tasks.Task.WhenAny(pending.Task, System.Threading.Tasks.Task.Delay(2000)) != pending.Task)
            {
                if (driver && routine != null)
                    driver.StopCoroutine(routine);
                return PipelineCommandResult.Fail("No rendered Player frame within two seconds.");
            }
            return await pending.Task;
        }

        static System.Collections.IEnumerator ReadFrame(System.Threading.Tasks.TaskCompletionSource<PipelineCommandResult> pending, bool allowRerender)
        {
            yield return new WaitForEndOfFrame();
            Texture2D image = null;
            PipelineCommandResult result;
            try
            {
                int width = Screen.width, height = Screen.height;
                if (width <= 0 || height <= 0 || (long)width * height > 16777216)
                    throw new InvalidOperationException("Unsupported screen size.");
                image = ScreenCapture.CaptureScreenshotAsTexture();
                var source = "screen";
                if (!image || IsEmpty(image))
                {
                    if (!allowRerender)
                        throw new InvalidOperationException("Player screen is empty.");
                    if (image) UnityEngine.Object.Destroy(image);
                    image = new Texture2D(width, height, TextureFormat.RGB24, false);
                    RenderOffscreen(image);
                    source = "rerender";
                }
                if (image.width != width || image.height != height)
                    throw new InvalidOperationException("No composited Player frame at the requested size.");
                result = PipelineCommandResult.Succeed(new
                {
                    frame = Time.frameCount, width, height, source, base64 = Convert.ToBase64String(image.EncodeToPNG())
                });
            }
            catch (Exception ex)
            {
                result = PipelineCommandResult.Fail(ex.Message);
            }
            finally
            {
                if (image) UnityEngine.Object.Destroy(image);
            }
            pending.TrySetResult(result);
        }

        static bool IsEmpty(Texture2D image)
        {
            var pixels = image.GetRawTextureData<byte>();
            for (int i = 0; i < pixels.Length; i++)
                if (pixels[i] != 0) return false;
            return true;
        }

        // Hidden Windows Players can return a completely transparent backbuffer.
        // Do not depend on the optional URP package in Built-in projects.
        // A single Base must account for every enabled on-screen Overlay.
        static Camera ResolveStack(Camera[] cameras, out Camera last)
        {
            var type = Type.GetType("UnityEngine.Rendering.Universal.UniversalAdditionalCameraData, Unity.RenderPipelines.Universal.Runtime");
            var renderType = type?.GetProperty("renderType");
            var stackProperty = type?.GetProperty("cameraStack");
            if (renderType == null || stackProperty == null)
                throw new InvalidOperationException("URP camera stack metadata is unavailable.");

            Camera root = null;
            Component rootData = null;
            var overlays = new HashSet<Camera>();
            foreach (var candidate in cameras)
            {
                var data = candidate.GetComponent(type);
                var role = data ? renderType.GetValue(data)?.ToString() : "Base";
                if (role == "Overlay")
                    overlays.Add(candidate);
                else if (role == "Base" && !root)
                {
                    root = candidate;
                    rootData = data;
                }
                else
                    throw new InvalidOperationException("Re-rendering requires exactly one URP Base camera.");
            }
            if (!root)
                throw new InvalidOperationException("No on-screen URP Base camera.");

            last = root;
            if (rootData && stackProperty.GetValue(rootData) is IEnumerable<Camera> stack)
            {
                foreach (var overlay in stack)
                {
                    if (!overlay || !overlay.isActiveAndEnabled) continue;
                    if (!overlays.Remove(overlay))
                        throw new InvalidOperationException("Ambiguous URP camera stack.");
                    last = overlay;
                }
            }
            if (overlays.Count != 0)
                throw new InvalidOperationException("An active Overlay camera is outside the URP stack.");
            return root;
        }

        static int UnusedLayer()
        {
            var used = 0;
            foreach (var t in UnityEngine.Object.FindObjectsByType<Transform>(FindObjectsInactive.Include, FindObjectsSortMode.None))
                used |= 1 << t.gameObject.layer;
            for (var layer = 31; layer >= 8; --layer)
                if ((used & (1 << layer)) == 0)
                    return layer;
            throw new InvalidOperationException("No unused layer to isolate the Overlay UI.");
        }

        static void RenderStack(Camera camera, RenderTexture target, bool hasUI)
        {
            var request = new RenderPipeline.StandardRequest { destination = target };
            if (!RenderPipeline.SupportsRenderRequest(camera, request))
                throw new InvalidOperationException("The Base camera cannot render a full URP stack.");
            void EmitUI(ScriptableRenderContext context, Camera current)
            {
                if (current.cameraType == CameraType.Game || current.cameraType == CameraType.VR)
                    ScriptableRenderContext.EmitGeometryForCamera(current);
            }
            if (hasUI) RenderPipelineManager.beginCameraRendering += EmitUI;
            try
            {
                RenderPipeline.SubmitRenderRequest(camera, request);
            }
            finally
            {
                if (hasUI) RenderPipelineManager.beginCameraRendering -= EmitUI;
            }
        }

        static void RenderOffscreen(Texture2D image)
        {
            var cameras = Camera.allCameras.Where(c => c.targetDisplay == 0 && !c.targetTexture).ToArray();
            var pipeline = GraphicsSettings.currentRenderPipeline;
            var urp = pipeline && pipeline.GetType().FullName == "UnityEngine.Rendering.Universal.UniversalRenderPipelineAsset";
            if (!urp && (pipeline || cameras.Length != 1))
                throw new InvalidOperationException("Re-rendering requires one Built-in camera or one URP stack.");
            Camera uiCamera = null;
            var camera = urp ? ResolveStack(cameras, out uiCamera) : cameras[0];
            if (!urp) uiCamera = camera;
            if (camera.rect != new Rect(0, 0, 1, 1))
                throw new InvalidOperationException("Re-rendering requires a full-screen camera.");

            var overlays = UnityEngine.Object.FindObjectsByType<Canvas>(FindObjectsSortMode.None)
                .Where(c => c.isActiveAndEnabled && c.isRootCanvas && c.targetDisplay == 0 &&
                    c.renderMode == RenderMode.ScreenSpaceOverlay)
                .Select(c => (canvas: c, c.worldCamera, c.planeDistance)).ToArray();
            var mask = uiCamera.cullingMask;
            var remap = overlays.Any(o => o.canvas.GetComponentsInChildren<CanvasRenderer>().Any(
                r => (mask & (1 << r.gameObject.layer)) == 0));
            if (remap && !urp)
                throw new InvalidOperationException("Camera mask excludes overlay UI.");

            // Keep an Overlay-only camera from also rendering unrelated objects on the UI layer.
            var layers = remap ? overlays.SelectMany(o => o.canvas.GetComponentsInChildren<Transform>(true))
                .Select(t => (t.gameObject, t.gameObject.layer)).ToArray() : Array.Empty<(GameObject gameObject, int layer)>();
            var temporaryLayer = remap ? UnusedLayer() : -1;
            var previous = RenderTexture.active;
            var target = RenderTexture.GetTemporary(image.width, image.height, 24, RenderTextureFormat.ARGB32);
            try
            {
                if (remap)
                {
                    uiCamera.cullingMask = mask | (1 << temporaryLayer);
                    foreach (var item in layers) item.gameObject.layer = temporaryLayer;
                }
                camera.targetTexture = target;
                foreach (var item in overlays)
                {
                    item.canvas.renderMode = RenderMode.ScreenSpaceCamera;
                    item.canvas.worldCamera = uiCamera;
                    item.canvas.planeDistance = uiCamera.nearClipPlane + 0.01f;
                }
                Canvas.ForceUpdateCanvases();
                if (urp) RenderStack(camera, target, overlays.Length > 0);
                else camera.Render();
                RenderTexture.active = target;
                image.ReadPixels(new Rect(0, 0, image.width, image.height), 0, 0, false);
            }
            finally
            {
                if (camera) camera.targetTexture = null;
                RenderTexture.active = previous;
                RenderTexture.ReleaseTemporary(target);
                if (remap)
                {
                    if (uiCamera) uiCamera.cullingMask = mask;
                    foreach (var item in layers)
                        if (item.gameObject) item.gameObject.layer = item.layer;
                }
                foreach (var item in overlays)
                {
                    if (!item.canvas) continue;
                    item.canvas.renderMode = RenderMode.ScreenSpaceOverlay;
                    item.canvas.worldCamera = item.worldCamera;
                    item.canvas.planeDistance = item.planeDistance;
                }
                Canvas.ForceUpdateCanvases();
            }
        }
    }

    static class PlayerMemorySnapshotCommands
    {
        static object s_Result = new { status = "idle" };
        static bool s_Running;

        [CliCommand("player_memory_snapshot", "Capture a .snap of this local development Player. Poll player_memory_snapshot_status.", RuntimeOnly = true, Effect = CommandEffect.Destructive, Tags = new[] { "observability/profiling" })]
        public static object Snapshot(
            [CliArg("file", "File name ending in .snap in the Player's persistent Pipeline/Profiles folder.", Required = true)] string file,
            [CliArg("confirm", "Allow capturing this Player's object and memory data.")] bool confirm = false)
        {
            if (!Debug.isDebugBuild || Application.isEditor || !confirm)
                throw new InvalidOperationException("This command requires a development Player and confirm=true.");
            if (s_Running)
                throw new InvalidOperationException("A Player memory snapshot is already running.");
            if (string.IsNullOrWhiteSpace(file) || file != Path.GetFileName(file) ||
                file.IndexOfAny(Path.GetInvalidFileNameChars()) >= 0 ||
                !string.Equals(Path.GetExtension(file), ".snap", StringComparison.OrdinalIgnoreCase))
                throw new ArgumentException("Provide a file name ending in '.snap' without a directory.", nameof(file));

            var folder = Path.Combine(Application.persistentDataPath, "Pipeline", "Profiles");
            var path = Path.Combine(folder, file);
            if (File.Exists(path))
                throw new IOException("The snapshot file already exists. Choose a new file name.");
            Directory.CreateDirectory(folder);
            var staging = Path.Combine(folder, $".{Guid.NewGuid():N}.snap");
            var buildGuid = Application.buildGUID;
            s_Running = true;
            s_Result = new { status = "capturing", path, target = "player", buildGuid };
            try
            {
                MemoryProfiler.TakeSnapshot(staging, (_, success) =>
                {
                    try
                    {
                        var bytes = success && File.Exists(staging) ? new FileInfo(staging).Length : 0;
                        if (bytes == 0)
                            throw new IOException("Unity did not write the Player memory snapshot.");
                        File.Move(staging, path);
                        s_Result = new { status = "completed", path, bytes, target = "player", buildGuid };
                    }
                    catch (Exception ex)
                    {
                        s_Result = new { status = "failed", path, message = ex.Message, target = "player", buildGuid };
                    }
                    finally
                    {
                        s_Running = false;
                        try { File.Delete(staging); }
                        catch (IOException) { }
                        catch (UnauthorizedAccessException) { }
                    }
                }, CaptureFlags.ManagedObjects | CaptureFlags.NativeObjects);
            }
            catch
            {
                s_Running = false;
                s_Result = new { status = "failed", path, target = "player", buildGuid };
                throw;
            }
            return s_Result;
        }

        [CliCommand("player_memory_snapshot_status", "Read the latest Player memory snapshot status.", MainThreadRequired = false, RuntimeOnly = true, Effect = CommandEffect.ReadOnly, Tags = new[] { "observability/profiling" })]
        public static object Status() => Volatile.Read(ref s_Result);
    }

    /// <summary>
    /// Runtime status information for Unity Player builds.
    /// Provides Player-appropriate status without Editor-specific APIs.
    /// </summary>
    static class RuntimeStatusCommand
    {
        [CliCommand("runtime_status", "Get comprehensive runtime application status", MainThreadRequired = true, RuntimeOnly = true, Effect = CommandEffect.ReadOnly, Tags = new[] { "runtime" })]
        public static RuntimeStatusResponse GetRuntimeStatus()
        {
            try
            {
                return new RuntimeStatusResponse
                {
                    // Application info
                    UnityVersion = Application.unityVersion,
                    Platform = Application.platform.ToString(),
                    BuildGuid = Application.buildGUID,
                    Version = Application.version,

                    // Runtime state
                    IsPlaying = true, // Always true in Player builds
                    TargetFrameRate = Application.targetFrameRate,
                    TimeScale = Time.timeScale,
                    RealTimeSinceStartup = Time.realtimeSinceStartup,

                    // Performance info
                    FrameCount = Time.frameCount,
                    LoadedLevelName = UnityEngine.SceneManagement.SceneManager.GetActiveScene().name,
                    LoadedLevelBuildIndex = UnityEngine.SceneManagement.SceneManager.GetActiveScene().buildIndex,

                    // Live performance telemetry (fps, frame time, memory, profiler counters)
                    Performance = BuildPerformanceTelemetry(),

                    // The driver's actual state and in-effect config — not just what Project
                    // Settings currently says, which can differ (live JSON in the Editor vs. the
                    // snapshot frozen into the Player at build time).
                    PipelineDriver = BuildDriverStatus(),

                    // Timestamp
                    Timestamp = DateTime.UtcNow
                };
            }
            catch (Exception ex)
            {
                Debug.LogError($"Pipeline: Runtime status command failed: {ex.Message}");
                throw;
            }
        }

        /// <summary>
        /// Null when no driver was ever bootstrapped (e.g. enableInBuilds was false), otherwise the
        /// driver's actual running state and the config values presently governing it.
        /// maxWorkItemsPerFrame is read via CurrentMaxWorkItemsPerFrame rather than the config
        /// directly, since that field alone can be tuned live after the driver started.
        /// </summary>
        private static RuntimePipelineDriverStatus BuildDriverStatus()
        {
            var driver = RuntimePipelineBootstrap.Instance;
            if (driver == null)
                return null;

            var config = driver.Config;
            return new RuntimePipelineDriverStatus
            {
                IsServerRunning = driver.IsServerRunning,
                ActualPort = driver.ActualPort,
                EnableInBuilds = config != null && config.enableInBuilds,
                RequestTimeoutMs = config != null ? config.requestTimeoutMs : 0,
                EnableAuditLogging = config != null && config.enableAuditLogging,
                AutoStart = config != null && config.autoStart,
                MaxWorkItemsPerFrame = driver.CurrentMaxWorkItemsPerFrame
            };
        }

        /// <summary>
        /// Assemble the live performance section from two independent sources:
        /// the per-frame <see cref="FrameStatsSampler"/> (fps / frame time / profiler counters), which only
        /// exists while a <see cref="RuntimePipelineDriver"/> is feeding it, and the Profiler memory APIs,
        /// which can be read on demand at any time. Frame-stat fields stay at their defaults (and
        /// <see cref="RuntimePerformanceTelemetry.FrameStatsAvailable"/> stays false) when no sampler is
        /// running — e.g. in EditMode tests — so a missing sampler degrades gracefully rather than throwing.
        /// </summary>
        private static RuntimePerformanceTelemetry BuildPerformanceTelemetry()
        {
            var perf = new RuntimePerformanceTelemetry();

            var sampler = FrameStatsSampler.Shared;
            if (sampler != null)
            {
                var snap = sampler.GetSnapshot();
                perf.FrameStatsAvailable = snap.Available;
                perf.SampleWindow = snap.SampleWindow;
                perf.Fps = snap.Fps;
                perf.AverageFrameTimeMs = snap.AverageFrameTimeMs;
                perf.MinFrameTimeMs = snap.MinFrameTimeMs;
                perf.MaxFrameTimeMs = snap.MaxFrameTimeMs;
                perf.LastFrameTimeMs = snap.LastFrameTimeMs;
                perf.GpuTimingAvailable = snap.GpuTimingAvailable;
                perf.CpuFrameTimeMs = snap.CpuFrameTimeMs;
                perf.GpuFrameTimeMs = snap.GpuFrameTimeMs;
                perf.Counters = snap.Counters;
            }
            else
            {
                perf.Counters = new Dictionary<string, double>();
            }

            // Memory is sampled directly (no per-frame accumulation needed). These return 0 in a
            // non-development build where the profiler is stripped, which is reported faithfully.
            perf.TotalAllocatedMemory = Profiler.GetTotalAllocatedMemoryLong();
            perf.TotalReservedMemory = Profiler.GetTotalReservedMemoryLong();
            perf.MonoUsedSize = Profiler.GetMonoUsedSizeLong();
            perf.MonoHeapSize = Profiler.GetMonoHeapSizeLong();
            perf.GcMemory = GC.GetTotalMemory(false);

            return perf;
        }
    }

    /// <summary>
    /// Response model for runtime status information.
    /// </summary>
    [Serializable]
    class RuntimeStatusResponse
    {
        // Application Information
        public string UnityVersion { get; set; }
        public string Platform { get; set; }
        public string BuildGuid { get; set; }
        public string Version { get; set; }
        
        // Runtime State
        public bool IsPlaying { get; set; } // Always true for Player builds
        public int TargetFrameRate { get; set; }
        public float TimeScale { get; set; }
        public float RealTimeSinceStartup { get; set; }

        // Performance Information
        public int FrameCount { get; set; }
        public string LoadedLevelName { get; set; }
        public int LoadedLevelBuildIndex { get; set; }

        // Live performance telemetry
        public RuntimePerformanceTelemetry Performance { get; set; }

        // The runtime Pipeline driver's actual state, or null if none was ever bootstrapped.
        public RuntimePipelineDriverStatus PipelineDriver { get; set; }

        // Metadata
        public DateTime Timestamp { get; set; }
    }

    /// <summary>
    /// The runtime Pipeline driver's actual state: whether its server is running, the port it's
    /// actually on, and the config values presently governing it. Distinct from what Project
    /// Settings > Pipeline > Runtime currently shows — that's live-editable in the Editor, while a
    /// running driver is working from whatever it was initialized with (a Player's is additionally
    /// frozen at build time). This is the authoritative "what's actually happening right now" view.
    /// </summary>
    [Serializable]
    class RuntimePipelineDriverStatus
    {
        public bool IsServerRunning { get; set; }
        public int ActualPort { get; set; }
        public bool EnableInBuilds { get; set; }
        public int RequestTimeoutMs { get; set; }
        public bool EnableAuditLogging { get; set; }
        public bool AutoStart { get; set; }

        /// <summary>The value actually governing the dispatcher right now — see RuntimePipelineDriver.CurrentMaxWorkItemsPerFrame.</summary>
        public int MaxWorkItemsPerFrame { get; set; }
    }

    /// <summary>
    /// Live performance telemetry for a running Player: rolling fps / frame-time statistics, optional
    /// CPU/GPU frame timing, memory usage, and a map of profiler counters. Frame-stat and counter fields
    /// are populated from the per-frame <see cref="FrameStatsSampler"/>; memory fields are read on demand.
    /// </summary>
    [Serializable]
    class RuntimePerformanceTelemetry
    {
        // Frame timing — sampled over a rolling window by the RuntimePipelineDriver.
        /// <summary>False when no sampler is running; the fps / frame-time fields below are then meaningless.</summary>
        public bool FrameStatsAvailable { get; set; }
        public int SampleWindow { get; set; }
        public float Fps { get; set; }
        public float AverageFrameTimeMs { get; set; }
        public float MinFrameTimeMs { get; set; }
        public float MaxFrameTimeMs { get; set; }
        public float LastFrameTimeMs { get; set; }

        // CPU/GPU frame timing via FrameTimingManager (not available on every platform).
        public bool GpuTimingAvailable { get; set; }
        public double CpuFrameTimeMs { get; set; }
        public double GpuFrameTimeMs { get; set; }

        // Memory (bytes) via the Profiler API; 0 when the profiler is stripped (non-development build).
        public long TotalAllocatedMemory { get; set; }
        public long TotalReservedMemory { get; set; }
        public long MonoUsedSize { get; set; }
        public long MonoHeapSize { get; set; }
        public long GcMemory { get; set; }

        // Profiler counters by reported name (e.g. DrawCalls, Triangles, GcAllocInFrame).
        public Dictionary<string, double> Counters { get; set; }
    }
}
