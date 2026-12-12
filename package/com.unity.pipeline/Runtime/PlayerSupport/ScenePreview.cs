#if UNITY_EDITOR || (UPIPE_SCENE_PREVIEW && DEVELOPMENT_BUILD && UNITY_STANDALONE_WIN)
using System;
using System.IO;
using UnityEngine;
#if !UNITY_EDITOR
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using UnityEngine.Rendering;
using UnityEngine.SceneManagement;
#endif

namespace Unity.Pipeline.Preview
{
    [Serializable]
    public sealed class PreviewPackage
    {
        public const int CurrentSchema = 1;
        public const string FileName = "preview-package.json";
        public const string CatalogName = "preview-catalog";
        public const string WindowsTarget = "StandaloneWindows64";
        public int schema;
        public string target;
        public string unityVersion;
        public string projectGuid;
        public string asset;
        public string replacementKind;
        public bool imageReplacement;
        public bool previewSession;
        public bool animationSampling;
        public bool prefabNodeCapture;
        public string bundle;
        public string[] dependencies;

        // UGUI remains optional in projects that only use the Renderer or Prefab preview.
        internal static Type FindImageType() => Type.GetType("UnityEngine.UI.Image, UnityEngine.UI");

        public static PreviewPackage Read(string directory)
        {
            var package = JsonUtility.FromJson<PreviewPackage>(File.ReadAllText(Path.Combine(directory, FileName)));
            if (package == null || package.schema != CurrentSchema || string.IsNullOrEmpty(package.asset) ||
                !IsFileName(package.bundle) || package.dependencies == null || Array.Exists(package.dependencies, name => !IsFileName(name)))
                throw new InvalidDataException("Invalid preview package metadata");
            return package;
        }

        private static bool IsFileName(string name) =>
            !string.IsNullOrEmpty(name) && name != "." && name != ".." &&
            name.IndexOfAny(new[] { '/', '\\', ':' }) < 0 && name.IndexOfAny(Path.GetInvalidFileNameChars()) < 0;
    }

#if !UNITY_EDITOR
    static class ScenePreview
    {
        private const int ImageSize = 768;
        private const int PreviewLayer = 31;

        [Serializable]
        private class Result
        {
            public bool success;
            public string stage;
            public string message;
            public string asset;
            public string graphicsDevice;
            public string renderMode;
            public int width;
            public int height;
            public int canvases;
            public int renderers;
            public int missingScripts;
            public string[] behaviourTypes;
        }

        [Serializable]
        private class ReplacementResult : Result
        {
            public string scene;
            public string node;
            public string component;
            public string replacementKind;
            public string beforeAsset;
            public string afterAsset;
            public int materialSlot;
            public int beforeFrame;
            public int afterFrame;
        }

        [Serializable]
        private sealed class UrpReplacementResult : ReplacementResult
        {
            public string renderPipeline = "URP";
            public string camera;
        }

        [Serializable]
        private class SampledPrefabResult : Result
        {
            public string clip;
            public float time;
            public float clipLength;
        }

        [Serializable]
        private sealed class UrpPrefabResult : SampledPrefabResult
        {
            public string renderPipeline = "URP";
            public string camera;
        }

        [Serializable]
        private sealed class ImageCrop
        {
            public int x;
            public int y;
            public int width;
            public int height;
        }

        [RuntimeInitializeOnLoadMethod(RuntimeInitializeLoadType.AfterSceneLoad)]
        private static void Initialize()
        {
            var args = Environment.GetCommandLineArgs();
            var session = Array.IndexOf(args, "-upipe-preview-session");
            if (session >= 0 && session + 1 < args.Length)
            {
                _ = RunSession(args[session + 1]);
                return;
            }
            var index = Array.IndexOf(args, "-upipe-scene-preview");
            if (index < 0 || args.Length <= index + 2)
                return;
            var width = ImageSize;
            var height = ImageSize;
            if (args.Length > index + 4)
            {
                int.TryParse(args[index + 3], out width);
                int.TryParse(args[index + 4], out height);
            }
            var node = args.Length > index + 6 ? args[index + 5] : null;
            var slot = 0;
            if (node != null && !int.TryParse(args[index + 6], out slot))
                slot = -1;
            var image = args.Length > index + 7 && args[index + 7] == "image";
            var crop = image && args.Length > index + 8 && args[index + 8] == "crop";
            _ = Run(new SessionRequest { directory = args[index + 1], width = width, height = height,
                node = node, slot = slot, image = image, crop = crop }, args[index + 2]);
        }

        private static async Task Run(SessionRequest job, string output)
        {
            var exit = 1;
            try
            {
                var request = Path.Combine(output, "request.json");
                if (File.Exists(request))
                    job = JsonUtility.FromJson<SessionRequest>(File.ReadAllText(request));
                var result = await Render(job, output);
                File.WriteAllText(Path.Combine(output, "result.json"), JsonUtility.ToJson(result));
                exit = result.success ? 0 : 1;
            }
            finally
            {
                Application.Quit(exit);
            }
        }

        [Serializable]
        private sealed class SessionRequest
        {
            public string directory = "";
            public int width = 0;
            public int height = 0;
            public string node = "";
            public int slot = 0;
            public bool image = false;
            public bool crop = false;
            public string clip = "";
            public string captureNode = "";
            public float time = 0;
        }

        // A private directory per batch and monotonic request directories keep
        // previous receipts and PNGs out of subsequent cases. No listener is needed.
        private static async Task RunSession(string root)
        {
            var exit = 1;
            try
            {
                var stop = Path.Combine(root, "stop");
                for (var id = 1; ; id++)
                {
                    var output = Path.Combine(root, id.ToString(System.Globalization.CultureInfo.InvariantCulture));
                    var request = Path.Combine(output, "request.json");
                    var idle = System.Diagnostics.Stopwatch.StartNew();
                    while (!File.Exists(request))
                    {
                        if (File.Exists(stop))
                        {
                            exit = 0;
                            return;
                        }
                        if (idle.Elapsed.TotalMinutes > 5)
                            throw new TimeoutException("Preview session idle timeout");
                        await Task.Delay(20);
                    }
                    var job = JsonUtility.FromJson<SessionRequest>(File.ReadAllText(request));
                    var result = await Render(job, output);
                    // Render has already unloaded the temporary scene and bundles.
                    // Never reuse a host with uncertain cleanup.
                    var temp = Path.Combine(output, "result.tmp");
                    File.WriteAllText(temp, JsonUtility.ToJson(result));
                    File.Move(temp, Path.Combine(output, "result.json"));
                    if (result.stage == "cleanup")
                        return;
                }
            }
            catch (Exception ex)
            {
                Debug.LogException(ex);
            }
            finally
            {
                Application.Quit(exit);
            }
        }

        private static async Task<Result> Render(SessionRequest job, string output)
        {
            var directory = job.directory;
            var width = job.width;
            var height = job.height;
            var node = string.IsNullOrEmpty(job.node) ? null : job.node;
            var pipeline = GraphicsSettings.currentRenderPipeline;
            var urp = pipeline != null &&
                pipeline.GetType().FullName == "UnityEngine.Rendering.Universal.UniversalRenderPipelineAsset";
            Result result;
            if (node == null)
                result = urp ? new UrpPrefabResult() : string.IsNullOrEmpty(job.clip) ? new Result() : new SampledPrefabResult();
            else
                result = urp ? new UrpReplacementResult() : new ReplacementResult();
            result.stage = "validate";
            result.graphicsDevice = SystemInfo.graphicsDeviceType.ToString();
            result.width = width;
            result.height = height;
            var bundles = new List<AssetBundle>();
            var scene = default(Scene);
            try
            {
                if (width < 64 || width > 4096 || height < 64 || height > 4096)
                    throw new ArgumentException("Preview width and height must be between 64 and 4096");
                var package = PreviewPackage.Read(directory);
                result.asset = package.asset;
                if (package.target != PreviewPackage.WindowsTarget || package.unityVersion != Application.unityVersion)
                    throw new InvalidDataException("Preview package target or Unity version does not match this Player");
                if (SystemInfo.graphicsDeviceType == GraphicsDeviceType.Null)
                    throw new InvalidOperationException("Scene Preview requires a graphics device");
                if (pipeline != null && !urp)
                    throw new InvalidOperationException("Scene Preview requires the Built-in Render Pipeline or URP");
                if (string.IsNullOrEmpty(package.replacementKind) != (node == null))
                    throw new ArgumentException("A scene replacement requires a Sprite or Material bundle and a target node");

                var host = SceneManager.GetSceneByBuildIndex(0);
                result.stage = "dependency";
                foreach (var dependency in package.dependencies)
                    await LoadBundle(directory, dependency, bundles);
                result.stage = "bundle";
                var root = await LoadBundle(directory, package.bundle, bundles);
                if (node != null)
                {
                    await RenderReplacement(host, root, package, node, job.slot, output, (ReplacementResult)result, job.image, job.crop);
                }
                else
                {
                    var load = root.LoadAssetAsync<GameObject>(package.asset);
                    await Wait(load);
                    var prefab = load.asset as GameObject;
                    if (prefab == null)
                        throw new InvalidDataException("Preview Prefab is absent from its bundle");
                    result.stage = "scene";
                    scene = SceneManager.CreateScene("UPipe Scene Preview", new CreateSceneParameters(LocalPhysicsMode.Physics3D));
                    await RenderPrefab(scene, prefab, output, result, job);
                }
                result.success = true;
                result.stage = "completed";
            }
            catch (Exception ex)
            {
                result.message = ex.Message;
            }
            finally
            {
                try
                {
                    if (scene.IsValid())
                        await Wait(SceneManager.UnloadSceneAsync(scene));
                    for (var i = bundles.Count - 1; i >= 0; --i)
                        bundles[i].Unload(true);
                }
                catch (Exception ex)
                {
                    result.success = false;
                    result.stage = "cleanup";
                    result.message = ex.Message;
                }
            }
            return result;
        }

        // Resolve the clip on its owning GameObject so nested animation bindings
        // stay relative to the same root as in the authored Prefab.
        private static Action PrepareSample(GameObject clone, SessionRequest job, SampledPrefabResult result)
        {
            result.stage = "sample";
            result.clip = job.clip;
            result.time = job.time;
            GameObject owner = null;
            AnimationClip selected = null;
            void Match(GameObject target, AnimationClip clip)
            {
                if (clip == null || clip.name != job.clip)
                    return;
                if (selected != null && (owner != target || selected != clip))
                    throw new InvalidOperationException("Ambiguous animation clip in Prefab: " + job.clip);
                owner = target;
                selected = clip;
            }

            foreach (var animator in clone.GetComponentsInChildren<Animator>(true))
            {
                animator.enabled = false;
                var controller = animator.runtimeAnimatorController;
                if (controller != null)
                    foreach (var clip in controller.animationClips)
                        Match(animator.gameObject, clip);
            }
            foreach (var animation in clone.GetComponentsInChildren<Animation>(true))
            {
                animation.enabled = false;
                foreach (AnimationState state in animation)
                    Match(animation.gameObject, state.clip);
            }
            if (selected == null)
                throw new InvalidOperationException("Animation clip not found in Prefab: " + job.clip);
            result.clipLength = selected.length;
            if (float.IsNaN(job.time) || job.time < 0 || job.time > selected.length)
                throw new ArgumentOutOfRangeException("time", "Sample time must be within the animation clip duration");
            return () => selected.SampleAnimation(owner, job.time);
        }

        private static async Task RenderPrefab(Scene scene, GameObject prefab, string output, Result result, SessionRequest job)
        {
            var urp = result is UrpPrefabResult;
            var layer = urp ? FindUnusedLayer("No free layer is available to isolate the URP preview Prefab") : PreviewLayer;
            var stage = CreateRoot("Preview", scene, layer);
            stage.SetActive(false);
            var clone = UnityEngine.Object.Instantiate(prefab, stage.transform, false);
            foreach (var transform in clone.GetComponentsInChildren<Transform>(true))
                transform.gameObject.layer = layer;
            if (urp)
            {
                foreach (var authoredCamera in clone.GetComponentsInChildren<Camera>(true))
                    authoredCamera.enabled = false;
            }
            var behaviours = clone.GetComponentsInChildren<MonoBehaviour>(true);
            result.behaviourTypes = behaviours.Where(item => item != null).Select(item => item.GetType().FullName).Distinct().ToArray();
            result.missingScripts = behaviours.Count(item => item == null);
            if (result.missingScripts > 0)
                throw new InvalidDataException("Prefab contains missing Player script types");
            // Do not advance controllers or fire autoplay events before sampling.
            var sample = string.IsNullOrEmpty(job.clip) ? null : PrepareSample(clone, job, (SampledPrefabResult)result);
            stage.SetActive(true);
            await Task.Yield();
            sample?.Invoke();

            result.stage = "render";
            var rootCanvases = clone.GetComponentsInChildren<Canvas>()
                .Where(canvas => canvas.isActiveAndEnabled && canvas.isRootCanvas)
                .ToArray();
            var screenCanvases = rootCanvases.Where(canvas => canvas.renderMode != RenderMode.WorldSpace).ToArray();
            var camera = CreateCamera(scene, result.width, result.height, layer);
            if (result is UrpPrefabResult urpResult)
            {
                urpResult.camera = camera.name;
                camera.allowHDR = false;
                camera.allowMSAA = false;
            }
            if (screenCanvases.Length > 0)
            {
                result.renderMode = "canvas";
                result.canvases = screenCanvases.Length;
                foreach (var canvas in screenCanvases)
                {
                    canvas.renderMode = RenderMode.ScreenSpaceCamera;
                    canvas.worldCamera = camera;
                    canvas.targetDisplay = 0;
                    canvas.planeDistance = 0.5f;
                }
            }
            else
            {
                var renderers = clone.GetComponentsInChildren<Renderer>().Where(item => item.enabled).ToArray();
                if (renderers.Length > 0)
                {
                    result.renderMode = "mesh";
                    result.renderers = renderers.Length;
                    FrameMesh(camera, scene, renderers);
                }
                else
                {
                    result.renderMode = "worldCanvas";
                    Canvas.ForceUpdateCanvases();
                    result.canvases = FrameWorldCanvases(camera, rootCanvases);
                }
            }
            if (urp)
            {
                foreach (var canvas in rootCanvases)
                    canvas.worldCamera = camera;
            }
            var hostLights = urp ? UnityEngine.Object.FindObjectsOfType<Light>()
                .Where(light => light.enabled && light.gameObject.scene != scene).ToArray() : Array.Empty<Light>();
            foreach (var light in hostLights)
                light.enabled = false;
            try
            {
                Action<Texture2D> saveNode = null;
                if (!string.IsNullOrEmpty(job.captureNode))
                {
                    result.stage = "captureNode";
                    var target = FindNode(clone.transform.Cast<Transform>(), job.captureNode);
                    var rect = target.transform as RectTransform;
                    var canvas = target.GetComponentInParent<Canvas>()?.rootCanvas;
                    if (rect == null || !target.activeInHierarchy || canvas == null || !canvas.isActiveAndEnabled)
                        throw new InvalidOperationException("Expected an active RectTransform under a Canvas: " + job.captureNode);
                    saveNode = texture =>
                    {
                        // Project while the requested render target is still bound. Use the
                        // same readback as the full frame to preserve masks and occlusion.
                        var region = ImagePixelBounds(rect, canvas, camera, result.width, result.height, true);
                        File.WriteAllBytes(Path.Combine(output, "node.png"), EncodeCrop(texture, region));
                        WriteCrop(output, region, result.height);
                    };
                }
                var pixels = Capture(camera, result.width, result.height, urp, urp && rootCanvases.Length > 0, saveNode: saveNode);
                File.WriteAllBytes(Path.Combine(output, "preview.png"), pixels);
            }
            finally
            {
                foreach (var light in hostLights)
                    light.enabled = true;
            }
        }

        private static async Task RenderReplacement(Scene host, AssetBundle bundle, PreviewPackage package, string node,
            int slot, string output, ReplacementResult result, bool image, bool crop)
        {
            result.renderMode = "sceneReplacement";
            result.node = node;
            result.replacementKind = package.replacementKind;
            result.stage = "scene";
            if (!host.IsValid() || !host.isLoaded)
                throw new InvalidOperationException("The preview host scene is not loaded");
            result.scene = host.path;

            var target = FindNode(host, node);
            if (!target.activeInHierarchy)
                throw new InvalidOperationException("Target node is inactive: " + node);
            if (image)
            {
                result.stage = "replacement";
                await RenderImageReplacement(host, target, bundle, package, output, result, crop);
                return;
            }
            var urp = result as UrpReplacementResult;
            var camera = FindHostCamera(host, urp != null);
            if (urp != null)
                urp.camera = camera.name;
            result.stage = "replacement";
            if (package.replacementKind == "sprite")
            {
                if (slot != 0)
                    throw new ArgumentException("Material slots only apply to Material replacement");
                var renderers = target.GetComponents<SpriteRenderer>();
                if (renderers.Length != 1 || !renderers[0].enabled)
                    throw new InvalidOperationException("Target node needs exactly one enabled SpriteRenderer");
                var renderer = renderers[0];
                var replacement = await LoadReplacementSprite(bundle, package.asset);
                var original = renderer.sprite;
                result.component = nameof(SpriteRenderer);
                result.beforeAsset = original != null ? original.name : null;
                result.afterAsset = replacement.name;
                CaptureReplacement(camera, output, result, () => renderer.sprite = replacement, () => renderer.sprite = original);
            }
            else if (package.replacementKind == "material")
            {
                var renderers = target.GetComponents<Renderer>();
                if (renderers.Length != 1 || !renderers[0].enabled)
                    throw new InvalidOperationException("Target node needs exactly one enabled Renderer");
                var renderer = renderers[0];
                var replacement = await LoadReplacementMaterial(bundle, package.asset);
                var original = renderer.sharedMaterials;
                if (slot < 0 || slot >= original.Length)
                    throw new ArgumentOutOfRangeException(nameof(slot), "Material slot is outside the renderer's material array");
                var updated = (Material[])original.Clone();
                updated[slot] = replacement;
                result.component = renderer.GetType().Name;
                result.materialSlot = slot;
                result.beforeAsset = original[slot] != null ? original[slot].name : null;
                result.afterAsset = replacement.name;
                CaptureReplacement(camera, output, result, () => renderer.sharedMaterials = updated, () => renderer.sharedMaterials = original);
            }
            else
            {
                throw new InvalidDataException("Unknown replacement kind in the preview bundle");
            }
        }

        private static async Task<Sprite> LoadReplacementSprite(AssetBundle bundle, string asset)
        {
            var load = bundle.LoadAssetWithSubAssetsAsync<Sprite>(asset);
            await Wait(load);
            var sprites = load.allAssets.OfType<Sprite>().ToArray();
            if (sprites.Length != 1)
                throw new InvalidDataException("Expected exactly one Sprite in the preview bundle");
            return sprites[0];
        }

        private static async Task<Material> LoadReplacementMaterial(AssetBundle bundle, string asset)
        {
            var load = bundle.LoadAssetAsync<Material>(asset);
            await Wait(load);
            var material = load.asset as Material;
            if (material == null)
                throw new InvalidDataException("Material is absent from the preview bundle");
            return material;
        }

        private static Camera FindHostCamera(Scene host, bool urp = false)
        {
            var hostCameras = Camera.allCameras.Where(camera => camera.gameObject.scene == host);
            var cameras = urp ? FindUrpBaseCameras(hostCameras) : hostCameras.ToArray();
            var main = cameras.Where(camera => camera.CompareTag("MainCamera")).ToArray();
            var candidates = main.Length > 0 ? main : cameras;
            if (candidates.Length != 1)
                throw new InvalidOperationException(urp
                    ? "The host scene needs one enabled URP Base camera tagged MainCamera or exactly one enabled Base camera"
                    : "The host scene needs one enabled MainCamera or one enabled camera");
            return candidates[0];
        }

        private static Camera[] FindUrpBaseCameras(IEnumerable<Camera> cameras)
        {
            var cameraDataType = FindUrpCameraDataType();
            var renderType = cameraDataType?.GetProperty("renderType");
            if (renderType == null)
                throw new InvalidOperationException("Could not determine the URP camera render type in this Player");
            return cameras.Where(camera =>
            {
                // URP treats a camera without additional camera data as a Base camera.
                var data = camera.GetComponent(cameraDataType);
                return data == null || renderType.GetValue(data)?.ToString() == "Base";
            }).ToArray();
        }

        private static Type FindUrpCameraDataType() => Type.GetType(
            "UnityEngine.Rendering.Universal.UniversalAdditionalCameraData, Unity.RenderPipelines.Universal.Runtime");

        private static IEnumerable<Camera> ActiveUrpOverlays(Camera baseCamera)
        {
            var dataType = FindUrpCameraDataType();
            var data = baseCamera.GetComponent(dataType);
            var stack = data == null ? null : dataType.GetProperty("cameraStack")?.GetValue(data) as IEnumerable<Camera>;
            var renderType = dataType.GetProperty("renderType");
            return (stack ?? Enumerable.Empty<Camera>()).Where(camera =>
                camera != null && camera.isActiveAndEnabled && camera.gameObject.scene == baseCamera.gameObject.scene &&
                camera.GetComponent(dataType) is Component overlayData &&
                renderType?.GetValue(overlayData)?.ToString() == "Overlay");
        }

        private static Camera ResolveImageCamera(Scene host, Canvas canvas, bool urp)
        {
            if (canvas.renderMode != RenderMode.ScreenSpaceCamera)
                return FindHostCamera(host, urp);

            var camera = canvas.worldCamera;
            if (camera == null || !camera.isActiveAndEnabled || camera.gameObject.scene != host)
                throw new InvalidOperationException("The UGUI Canvas needs an enabled camera in the host scene");
            if (!urp)
                return camera;

            var baseCameras = FindUrpBaseCameras(Camera.allCameras.Where(item => item.gameObject.scene == host));
            if (baseCameras.Contains(camera))
                return camera;
            var owners = baseCameras.Where(item => ActiveUrpOverlays(item).Contains(camera)).ToArray();
            if (owners.Length != 1)
                throw new InvalidOperationException("The UGUI Canvas Overlay camera needs exactly one enabled URP Base camera stack");
            return owners[0];
        }

        private static async Task RenderImageReplacement(Scene host, GameObject target, AssetBundle bundle,
            PreviewPackage package, string output, ReplacementResult result, bool crop)
        {
            var imageType = PreviewPackage.FindImageType();
            if (imageType == null)
                throw new InvalidOperationException("UGUI Image is unavailable in this preview Player");
            var images = target.GetComponents(imageType);
            if (images.Length != 1 || !(images[0] is Behaviour image) || !image.isActiveAndEnabled)
                throw new InvalidOperationException("Target node needs exactly one enabled UGUI Image");
            var canvas = image.GetComponentInParent<Canvas>()?.rootCanvas;
            if (canvas == null || !canvas.isActiveAndEnabled)
                throw new InvalidOperationException("The UGUI Image needs an enabled root Canvas");
            var camera = ResolveImageCamera(host, canvas, result is UrpReplacementResult);
            if (result is UrpReplacementResult urp)
                urp.camera = camera.name;
            Func<RectInt> pixelRegion = null;
            if (crop)
                pixelRegion = () => ImagePixelBounds((RectTransform)target.transform, canvas, camera, result.width, result.height);

            result.component = "Image";
            if (package.replacementKind == "sprite")
            {
                var replacement = await LoadReplacementSprite(bundle, package.asset);
                var property = imageType.GetProperty("overrideSprite");
                var original = (Sprite)property.GetValue(image);
                // overrideSprite reads the effective sprite even when there is no override.
                var baseSprite = (Sprite)imageType.GetProperty("sprite").GetValue(image);
                var restore = original == baseSprite ? null : original;
                result.beforeAsset = original != null ? original.name : null;
                result.afterAsset = replacement.name;
                CaptureImageReplacement(host, camera, output, result,
                    () => property.SetValue(image, replacement), () => property.SetValue(image, restore), pixelRegion);
            }
            else if (package.replacementKind == "material")
            {
                var replacement = await LoadReplacementMaterial(bundle, package.asset);
                var property = imageType.GetProperty("material");
                var original = (Material)property.GetValue(image);
                result.beforeAsset = original != null ? original.name : null;
                result.afterAsset = replacement.name;
                // Let UGUI derive the stencil material from Image.material on each rebuild.
                CaptureImageReplacement(host, camera, output, result,
                    () => property.SetValue(image, replacement), () => property.SetValue(image, original), pixelRegion);
            }
            else
            {
                throw new InvalidDataException("Unknown replacement kind in the preview bundle");
            }
        }

        private static void CaptureImageReplacement(Scene host, Camera camera, string output, ReplacementResult result,
            Action replace, Action restore, Func<RectInt> pixelRegion)
        {
            var overlays = UnityEngine.Object.FindObjectsOfType<Canvas>()
                .Where(canvas => canvas.isActiveAndEnabled && canvas.isRootCanvas && canvas.gameObject.scene == host &&
                    canvas.renderMode == RenderMode.ScreenSpaceOverlay && canvas.targetDisplay == camera.targetDisplay)
                .Select(canvas => (canvas, canvas.worldCamera, canvas.planeDistance)).ToArray();
            var urp = result is UrpReplacementResult;
            // URP 14 skips the screen overlay pass for a render texture. Bind those Canvases
            // to the last enabled camera of the selected stack so the UI draws over the stack.
            var overlayCamera = urp && overlays.Length > 0 ? ActiveUrpOverlays(camera).LastOrDefault() ?? camera : camera;
            var originalMask = overlayCamera.cullingMask;
            var layers = urp ? overlays.SelectMany(overlay => overlay.canvas.GetComponentsInChildren<Transform>(true))
                .Select(item => (item.gameObject, item.gameObject.layer)).ToArray() : Array.Empty<(GameObject gameObject, int layer)>();
            var remap = layers.Any(item => (originalMask & (1 << item.layer)) == 0);
            try
            {
                if (remap)
                {
                    // Include only the overlay hierarchy, without drawing scene objects on its old layers.
                    var layer = FindUnusedLayer("No free layer is available to render the URP Overlay Canvas");
                    overlayCamera.cullingMask |= 1 << layer;
                    foreach (var item in layers)
                        item.gameObject.layer = layer;
                }
                foreach (var overlay in overlays)
                {
                    overlay.canvas.renderMode = RenderMode.ScreenSpaceCamera;
                    overlay.canvas.worldCamera = overlayCamera;
                    overlay.canvas.planeDistance = overlayCamera.nearClipPlane +
                        Mathf.Min(0.01f, (overlayCamera.farClipPlane - overlayCamera.nearClipPlane) * 0.5f);
                }
                CaptureReplacement(camera, output, result, replace, restore, refreshCanvases: urp, pixelRegion: pixelRegion);
            }
            finally
            {
                if (remap)
                {
                    foreach (var item in layers)
                        item.gameObject.layer = item.layer;
                    overlayCamera.cullingMask = originalMask;
                }
                foreach (var overlay in overlays)
                {
                    overlay.canvas.renderMode = RenderMode.ScreenSpaceOverlay;
                    overlay.canvas.worldCamera = overlay.worldCamera;
                    overlay.canvas.planeDistance = overlay.planeDistance;
                }
            }
        }

        private static RectInt ImagePixelBounds(RectTransform image, Canvas canvas, Camera hostCamera, int width, int height, bool snap = false)
        {
            var corners = new Vector3[4];
            image.GetWorldCorners(corners);
            // For a World Space Canvas, worldCamera handles UI events. The host camera renders it.
            var camera = canvas.renderMode == RenderMode.ScreenSpaceCamera ? canvas.worldCamera : hostCamera;
            var viewport = camera.rect;
            var min = new Vector2(float.PositiveInfinity, float.PositiveInfinity);
            var max = new Vector2(float.NegativeInfinity, float.NegativeInfinity);
            foreach (var corner in corners)
            {
                var point = corner;
                if (canvas.renderMode != RenderMode.ScreenSpaceOverlay)
                {
                    point = camera.WorldToViewportPoint(corner);
                    if (point.z <= 0)
                        throw new InvalidOperationException("The UGUI Image crosses the back of its render camera");
                    point.x = (viewport.x + point.x * viewport.width) * width;
                    point.y = (viewport.y + point.y * viewport.height) * height;
                }
                if (snap)
                {
                    // Avoid a one-pixel drift when an integer edge is projected through floats.
                    if (Mathf.Abs(point.x - Mathf.Round(point.x)) < 0.001f) point.x = Mathf.Round(point.x);
                    if (Mathf.Abs(point.y - Mathf.Round(point.y)) < 0.001f) point.y = Mathf.Round(point.y);
                }
                min = Vector2.Min(min, point);
                max = Vector2.Max(max, point);
            }
            var x = Mathf.Clamp(Mathf.FloorToInt(min.x), 0, width);
            var y = Mathf.Clamp(Mathf.FloorToInt(min.y), 0, height);
            var right = Mathf.Clamp(Mathf.CeilToInt(max.x), 0, width);
            var top = Mathf.Clamp(Mathf.CeilToInt(max.y), 0, height);
            if (right <= x || top <= y)
                throw new InvalidOperationException("The UGUI Image has no pixels within the rendered frame");
            return new RectInt(x, y, right - x, top - y);
        }

        private static int FindUnusedLayer(string failure)
        {
            var used = 0;
            foreach (var item in UnityEngine.Object.FindObjectsOfType<Transform>(true))
                used |= 1 << item.gameObject.layer;
            for (var layer = 31; layer >= 0; --layer)
                if ((used & (1 << layer)) == 0)
                    return layer;
            throw new InvalidOperationException(failure);
        }

        private static GameObject FindNode(Scene host, string path) =>
            FindNode(host.GetRootGameObjects().Select(root => root.transform), path);

        private static GameObject FindNode(IEnumerable<Transform> siblings, string path)
        {
            var parts = path.Split('/');
            if (parts.Length < 2 || parts[0] != "" || parts.Skip(1).Any(string.IsNullOrEmpty))
                throw new ArgumentException("Expected an absolute node path such as /Stage/Target");
            Transform current = null;
            foreach (var part in parts.Skip(1))
            {
                var matches = siblings.Where(item => item.name == part).Take(2).ToArray();
                if (matches.Length == 0)
                    throw new InvalidOperationException("Target node was not found: " + path);
                if (matches.Length > 1)
                    throw new InvalidOperationException("Target node path is ambiguous at: " + part);
                current = matches[0];
                siblings = current.Cast<Transform>();
            }
            return current.gameObject;
        }

        private static void CaptureReplacement(Camera camera, string output, ReplacementResult result, Action replace, Action restore,
            bool refreshCanvases = false, Func<RectInt> pixelRegion = null)
        {
            result.stage = "render";
            result.beforeFrame = Time.frameCount;
            var urp = result is UrpReplacementResult;
            var crop = default(RectInt);
            Func<RectInt> beforeRegion = null;
            Func<RectInt> afterRegion = null;
            if (pixelRegion != null)
            {
                // Both renders use the same rectangle from the original layout.
                beforeRegion = () => crop = pixelRegion();
                afterRegion = () => crop;
            }
            var before = Capture(camera, result.width, result.height, urp, refreshCanvases, beforeRegion);
            byte[] after;
            try
            {
                replace();
                result.afterFrame = Time.frameCount;
                after = Capture(camera, result.width, result.height, urp, refreshCanvases, afterRegion);
            }
            finally
            {
                restore();
            }
            File.WriteAllBytes(Path.Combine(output, "before.png"), before);
            File.WriteAllBytes(Path.Combine(output, "preview.png"), after);
            if (pixelRegion != null)
                WriteCrop(output, crop, result.height);
        }

        private static void WriteCrop(string output, RectInt crop, int height)
        {
            var receipt = new ImageCrop { x = crop.x, y = height - crop.yMax, width = crop.width, height = crop.height };
            File.WriteAllText(Path.Combine(output, "crop.json"), JsonUtility.ToJson(receipt));
        }

        private static GameObject CreateRoot(string name, Scene scene, int layer = PreviewLayer)
        {
            var root = new GameObject(name) { layer = layer };
            SceneManager.MoveGameObjectToScene(root, scene);
            return root;
        }

        private static Camera CreateCamera(Scene scene, int width, int height, int layer)
        {
            var camera = CreateRoot("Preview Camera", scene, layer).AddComponent<Camera>();
            camera.enabled = false;
            camera.orthographic = true;
            camera.cullingMask = 1 << layer;
            camera.clearFlags = CameraClearFlags.SolidColor;
            camera.backgroundColor = new Color(0.12f, 0.14f, 0.17f);
            camera.aspect = (float)width / height;
            camera.nearClipPlane = 0.01f;
            return camera;
        }

        private static void FrameMesh(Camera camera, Scene scene, Renderer[] renderers)
        {
            var bounds = renderers[0].bounds;
            foreach (var renderer in renderers.Skip(1))
                bounds.Encapsulate(renderer.bounds);
            var radius = Mathf.Max(bounds.extents.magnitude, 0.05f);
            camera.transform.position = bounds.center + new Vector3(1, 0.72f, -1.4f).normalized * radius * 4;
            camera.transform.LookAt(bounds.center);
            camera.nearClipPlane = Mathf.Max(radius * 0.02f, 0.001f);
            camera.farClipPlane = radius * 8;
            camera.orthographicSize = radius * 1.12f * Mathf.Max(1, 1 / camera.aspect);

            var light = CreateRoot("Preview Light", scene).AddComponent<Light>();
            light.type = LightType.Directional;
            light.cullingMask = camera.cullingMask;
            light.intensity = 1.25f;
            light.transform.rotation = Quaternion.Euler(42, -35, 0);
        }

        private static int FrameWorldCanvases(Camera camera, Canvas[] canvases)
        {
            var orientation = Quaternion.identity;
            var inverse = Quaternion.identity;
            var bounds = default(Bounds);
            var count = 0;
            var corners = new Vector3[4];
            foreach (var canvas in canvases)
            {
                if (!(canvas.transform is RectTransform rect))
                    continue;
                rect.GetWorldCorners(corners);
                var right = corners[3] - corners[0];
                var up = corners[1] - corners[0];
                var area = Vector3.Cross(right, up).sqrMagnitude;
                if (float.IsNaN(area) || float.IsInfinity(area) || area <= 0)
                    continue;
                if (count == 0)
                {
                    // Project all roots into the first drawable Canvas's authored orientation.
                    orientation = rect.rotation;
                    inverse = Quaternion.Inverse(orientation);
                    bounds = new Bounds(inverse * corners[0], Vector3.zero);
                }
                foreach (var corner in corners)
                    bounds.Encapsulate(inverse * corner);
                count++;
            }
            if (count == 0)
                throw new InvalidDataException("Prefab needs an enabled Renderer or a non-empty root Canvas");

            var distance = Mathf.Max(0.05f, bounds.extents.magnitude);
            var position = bounds.center - Vector3.forward * (bounds.extents.z + distance);
            camera.transform.SetPositionAndRotation(orientation * position, orientation);
            camera.farClipPlane = bounds.size.z + distance * 2f;
            camera.orthographicSize = Mathf.Max(bounds.extents.y, bounds.extents.x / camera.aspect) * 1.12f;
            return count;
        }

        private static byte[] Capture(Camera camera, int width, int height, bool urp = false, bool refreshCanvases = false,
            Func<RectInt> pixelRegion = null, Action<Texture2D> saveNode = null)
        {
            var target = RenderTexture.GetTemporary(width, height, 24, RenderTextureFormat.ARGB32);
            var previous = RenderTexture.active;
            var previousTarget = camera.targetTexture;
            Texture2D pixels = null;
            try
            {
                if (!urp || refreshCanvases)
                {
                    camera.targetTexture = target;
                    Canvas.ForceUpdateCanvases();
                }
                if (urp)
                {
                    var request = new RenderPipeline.StandardRequest { destination = target };
                    if (!RenderPipeline.SupportsRenderRequest(camera, request))
                        throw new InvalidOperationException("The URP Base camera does not support a full camera stack render request");
                    if (refreshCanvases)
                        RenderPipelineManager.beginCameraRendering += EmitCanvasGeometry;
                    try
                    {
                        RenderPipeline.SubmitRenderRequest(camera, request);
                    }
                    finally
                    {
                        if (refreshCanvases)
                            RenderPipelineManager.beginCameraRendering -= EmitCanvasGeometry;
                    }
                }
                else
                    camera.Render();
                RenderTexture.active = target;
                var region = pixelRegion?.Invoke();
                pixels = new Texture2D(width, height, TextureFormat.RGB24, false);
                pixels.ReadPixels(new Rect(0, 0, width, height), 0, 0);
                saveNode?.Invoke(pixels);
                return region.HasValue ? EncodeCrop(pixels, region.Value) : ImageConversion.EncodeToPNG(pixels);
            }
            finally
            {
                camera.targetTexture = previousTarget;
                RenderTexture.active = previous;
                RenderTexture.ReleaseTemporary(target);
                if (pixels != null)
                    UnityEngine.Object.Destroy(pixels);
            }
        }

        private static byte[] EncodeCrop(Texture2D source, RectInt region)
        {
            // A RenderTexture subrect can use a different origin on Direct3D.
            // Crop the CPU texture so both outputs use the same pixel layout.
            const int bytesPerPixel = 3; // RGB24
            var cropped = new Texture2D(region.width, region.height, TextureFormat.RGB24, false);
            try
            {
                var sourcePixels = source.GetRawTextureData<byte>();
                var croppedPixels = cropped.GetRawTextureData<byte>();
                var rowBytes = region.width * bytesPerPixel;
                var sourceStride = source.width * bytesPerPixel;
                var start = region.y * sourceStride + region.x * bytesPerPixel;
                for (var row = 0; row < region.height; row++)
                    Unity.Collections.NativeArray<byte>.Copy(sourcePixels, start + row * sourceStride,
                        croppedPixels, row * rowBytes, rowBytes);
                return ImageConversion.EncodeToPNG(cropped);
            }
            finally
            {
                UnityEngine.Object.Destroy(cropped);
            }
        }

        private static void EmitCanvasGeometry(ScriptableRenderContext context, Camera camera)
        {
            // A manual URP render request does not go through the Player's normal UI geometry emission.
            if (camera.cameraType == CameraType.Game || camera.cameraType == CameraType.VR)
                ScriptableRenderContext.EmitGeometryForCamera(camera);
        }

        private static async Task Wait(AsyncOperation operation)
        {
            if (operation == null)
                throw new InvalidOperationException("Unity did not start the requested preview operation");
            while (!operation.isDone)
                await Task.Yield();
        }

        private static async Task<AssetBundle> LoadBundle(string directory, string file, List<AssetBundle> bundles)
        {
            var path = Path.Combine(directory, file);
            if (!File.Exists(path))
                throw new FileNotFoundException("Preview bundle is missing: " + file);
            var load = AssetBundle.LoadFromFileAsync(path);
            await Wait(load);
            if (load.assetBundle == null)
                throw new InvalidDataException("Unity could not load preview bundle: " + file);
            bundles.Add(load.assetBundle);
            return load.assetBundle;
        }
    }
#endif
}
#endif
