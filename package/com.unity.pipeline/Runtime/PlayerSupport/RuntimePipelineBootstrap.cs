using System.Collections.Generic;
using Unity.Pipeline.Config;
using UnityEngine;
#if !UNITY_EDITOR && DEVELOPMENT_BUILD && UNITY_STANDALONE_WIN
using System;
using System.Collections;
using System.IO;
using UnityEngine.SceneManagement;

// Even a scene with no Pipeline components can be launched by build-run.
[assembly: UnityEngine.Scripting.AlwaysLinkAssembly]
#endif

namespace Unity.Pipeline
{
    /// <summary>
    /// Creates the runtime Pipeline driver automatically when a Player boots (or Play Mode is
    /// entered in the Editor) — no scene setup required. Reads RuntimePipelineConfig (JSON-backed
    /// in the Editor, a build-baked Resources asset in a Player) and the build-baked
    /// RuntimePipelineBuildInfo from Resources; does nothing if no config exists or the config
    /// has the server disabled.
    /// </summary>
    public static class RuntimePipelineBootstrap
    {
        [RuntimeInitializeOnLoadMethod(RuntimeInitializeLoadType.BeforeSceneLoad)]
        static void RuntimeBootstrap()
        {
#if !UNITY_EDITOR && DEVELOPMENT_BUILD && UNITY_STANDALONE_WIN
            StartBuildRunCapture(Bootstrap());
#else
            Bootstrap();
#endif
        }

        /// <summary>
        /// The driver created by <see cref="Bootstrap"/>, or null if it has not run yet (or created
        /// nothing because there was no usable config). Reachable for tests and manual control.
        /// </summary>
        public static RuntimePipelineDriver Instance { get; internal set; }

        /// <summary>
        /// Core bootstrap logic, split out from the attributed entry point so tests can invoke it
        /// directly instead of waiting for a real domain/Player boot. Returns the created driver,
        /// or null if the server should not start (no config asset, or disabled). Idempotent: a
        /// second call returns the existing <see cref="Instance"/> rather than creating a duplicate.
        /// </summary>
        /// <returns>The created (or already-existing) driver, or null if the server should not start.</returns>
        public static RuntimePipelineDriver Bootstrap()
        {
            if (Instance != null)
                return Instance;

            var config = RuntimePipelineConfig.Load();
            if (config == null || !config.enableInBuilds)
                return null;

            var buildInfo = RuntimePipelineBuildInfo.Load();
            IReadOnlyList<string> roots = buildInfo != null
                ? (IReadOnlyList<string>)buildInfo.allowedReloadRoots
                : System.Array.Empty<string>();
            // Empty when there's no build info (e.g. play mode never built): the driver then rejects
            // every push, which is the correct strict default outside a real signed build.
            string pushPublicKey = buildInfo != null ? buildInfo.pushPublicKey : "";

            var go = new GameObject("Pipeline Runtime Driver") { hideFlags = HideFlags.DontSave };
            var driver = go.AddComponent<RuntimePipelineDriver>();
            driver.Initialize(config, roots, pushPublicKey);
            Instance = driver;
            return driver;
        }
#if !UNITY_EDITOR && DEVELOPMENT_BUILD && UNITY_STANDALONE_WIN
        [Serializable]
        private class FrameResult
        {
            public string scene;
            public int frame;
            public int width;
            public int height;
        }

        [Serializable]
        private sealed class ReadyFrameResult : FrameResult
        {
            public int sceneReadyFrame;
        }

        [Serializable]
        private sealed class CaptureReadiness
        {
            public string waitForScene;
            public int settleFrames;
        }

        private static void StartBuildRunCapture(RuntimePipelineDriver driver)
        {
            var args = Environment.GetCommandLineArgs();
            var index = Array.IndexOf(args, "-upipe-build-run");
            if (index < 0)
                return;
            if (index + 1 == args.Length)
            {
                Debug.LogError("Pipeline build-run requires an output directory.");
                Application.Quit(1);
                return;
            }

            CaptureReadiness readiness = null;
            var readinessIndex = Array.IndexOf(args, "-upipe-build-run-readiness", index + 2);
            if (readinessIndex >= 0)
            {
                try
                {
                    readiness = JsonUtility.FromJson<CaptureReadiness>(args[readinessIndex + 1]);
                    if (readiness == null || readiness.settleFrames < 0)
                        throw new ArgumentException("Invalid startup capture readiness options.");
                }
                catch (Exception exception)
                {
                    Debug.LogException(exception);
                    Application.Quit(1);
                    return;
                }
            }

            Application.runInBackground = true;
            Debug.Log("Pipeline build-run starting up the scene camera capture.");
            if (driver == null)
            {
                var host = new GameObject("Pipeline Startup Capture") { hideFlags = HideFlags.DontSave };
                driver = host.AddComponent<RuntimePipelineDriver>();
            }
            driver.StartCoroutine(Capture(args[index + 1], readiness));
        }

        private static IEnumerator Capture(string directory, CaptureReadiness readiness)
        {
            // A batch Player can update its scene without presenting a frame.
            // Render its startup camera into a texture after Start has run.
            yield return null;

            var sceneReadyFrame = -1;
            if (readiness != null)
            {
                var targetScene = string.IsNullOrEmpty(readiness.waitForScene) ? "the active scene" : readiness.waitForScene;
                Debug.Log($"Pipeline build-run waiting for {targetScene} and {readiness.settleFrames} additional frames.");
                var previousHandle = 0;
                while (true)
                {
                    var active = SceneManager.GetActiveScene();
                    if (!active.IsValid() || !active.isLoaded ||
                        (!string.IsNullOrEmpty(readiness.waitForScene) &&
                         !string.Equals(active.path, readiness.waitForScene, StringComparison.OrdinalIgnoreCase)))
                    {
                        sceneReadyFrame = -1;
                    }
                    else
                    {
                        var frame = Time.frameCount;
                        if (sceneReadyFrame < 0 || previousHandle != active.handle)
                        {
                            sceneReadyFrame = frame;
                            previousHandle = active.handle;
                        }
                        if (frame - sceneReadyFrame >= readiness.settleFrames)
                            break;
                    }
                    yield return null;
                }
            }

            Texture2D image = null;
            RenderTexture target = null;
            var previousActive = RenderTexture.active;
            Camera camera = null;
            RenderTexture previousTarget = null;
            var exit = 1;
            try
            {
                camera = Camera.main;
                if (camera == null)
                    throw new InvalidOperationException("Pipeline build-run needs a camera tagged MainCamera.");

                const int width = 640;
                const int height = 480;
                previousTarget = camera.targetTexture;
                target = RenderTexture.GetTemporary(width, height, 24, RenderTextureFormat.ARGB32);
                camera.targetTexture = target;
                camera.Render();
                RenderTexture.active = target;
                image = new Texture2D(width, height, TextureFormat.RGB24, false);
                image.ReadPixels(new Rect(0, 0, width, height), 0, 0);
                var scene = SceneManager.GetActiveScene();
                FrameResult result = readiness == null
                    ? new FrameResult()
                    : new ReadyFrameResult { sceneReadyFrame = sceneReadyFrame };
                result.scene = string.IsNullOrEmpty(scene.path) ? scene.name : scene.path;
                result.frame = Time.frameCount;
                result.width = image.width;
                result.height = image.height;
                File.WriteAllBytes(Path.Combine(directory, "frame.png"), image.EncodeToPNG());
                File.WriteAllText(Path.Combine(directory, "player-result.json"), JsonUtility.ToJson(result));
                Debug.Log($"Pipeline build-run captured frame {result.frame} in {result.scene}.");
                exit = 0;
            }
            catch (Exception exception)
            {
                Debug.LogException(exception);
            }
            finally
            {
                if (camera != null)
                    camera.targetTexture = previousTarget;
                RenderTexture.active = previousActive;
                if (target != null)
                    RenderTexture.ReleaseTemporary(target);
                if (image != null)
                    UnityEngine.Object.Destroy(image);
                Application.Quit(exit);
            }
        }
#endif
    }
}
