#if UNITY_EDITOR
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using Unity.Pipeline.Commands;
using Unity.Pipeline.Editor.Authoring;
using Unity.Pipeline.Models;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;
using UnityEngine.SceneManagement;

namespace Unity.Pipeline.Editor.Commands.Scenes
{
    /// <summary>
    /// Scene-management authoring commands (CLI-193): create / open / save scenes, inspect open
    /// scenes, control the active scene, snapshot a scene's hierarchy, and manage the build scene
    /// list. They build on the same foundation as the asset commands — paths go through the
    /// <see cref="ProjectPaths"/> sandbox and results come back as the canonical
    /// <see cref="AuthoringResult"/> envelope so an agent can chain follow-up calls.
    ///
    /// WHY the play-mode guard: <see cref="EditorSceneManager"/> mutations (new/open/save/setActive)
    /// are undefined and destructive while the editor is entering or in play mode — they can discard
    /// in-flight play-mode state or leave the scene manager inconsistent. Rather than risk corrupting
    /// state, every mutating command refuses up front with a clear, *recoverable* error (an
    /// <see cref="InvalidOperationException"/>, surfaced by the server as a 400 "Command Execution
    /// Failed" without touching scene state). The caller can exit play mode and retry.
    /// </summary>
    static class SceneCommands
    {
        private const string SceneExtension = ".unity";

        // create_scene --template values. "empty" is the historical default (blank scene); "default"
        // seeds Unity's built-in "3D" new-scene contents (Main Camera + Directional Light).
        private const string TemplateEmpty = "empty";
        private const string TemplateDefault = "default";

        #region Create / Open / Save

        [CliCommand("create_scene", "Create a new scene and save it to the given path under the authoring root.", Effect = CommandEffect.Destructive, Tags = new[] { "scenes" })]
        public static AuthoringResult CreateScene(
            [CliArg("path", "Scene path relative to the authoring root (default Assets/); the Assets/ prefix and the .unity extension are optional. e.g. Scenes/Level1", Required = true)] string path,
            [CliArg("additive", "Open the new scene additively alongside currently open scenes instead of replacing them.", DefaultValue = false)] bool additive = false,
            [CliArg("template", "Initial contents: 'empty' (default) for a blank scene, or 'default' to seed a Main Camera + Directional Light matching Unity's built-in 3D template.", DefaultValue = TemplateEmpty)] string template = TemplateEmpty,
            [CliArg("confirm", "Must be true to (a) replace currently open scenes that have unsaved changes (non-additive mode), or (b) overwrite a scene asset that already exists at the target path; without it the command refuses (destructive guard, discarded edits and asset overwrites are not undoable).")] bool confirm = false)
        {
            GuardNotPlaying("create_scene");

            // Validate the template up front (before touching scene state) so an unknown value fails
            // recoverably with a clear, enumerated error rather than silently doing the wrong thing.
            var sceneSetup = ResolveSceneSetup(template);

            if (!additive)
                GuardNoDirtyScenes("create_scene", confirm);

            var normalized = ResolveScenePath(path);
            if (!confirm && AssetDatabase.LoadAssetAtPath<SceneAsset>(normalized) != null)
                throw new ArgumentException($"Refusing to overwrite existing scene '{normalized}'. Pass confirm=true to overwrite it (scene asset overwrite is not undoable via Unity's Undo).");
            EnsureParentFolder(normalized);

            // NewSceneMode.Single replaces all open scenes; Additive keeps them. NewSceneSetup.EmptyScene
            // gives a blank scene (no default camera/light) — predictable for programmatic population;
            // NewSceneSetup.DefaultGameObjects gives exactly a Main Camera (tagged MainCamera) + a
            // Directional Light, identical to Unity's built-in "3D" new-scene template.
            var setup = additive ? NewSceneMode.Additive : NewSceneMode.Single;
            var scene = EditorSceneManager.NewScene(sceneSetup, setup);

            if (!EditorSceneManager.SaveScene(scene, normalized))
                throw new InvalidOperationException($"Failed to save new scene to '{normalized}'.");

            AssetDatabase.Refresh();
            return DescribeSceneAsset(normalized);
        }

        [CliCommand("open_scene", "Open an existing scene from the given path.", Effect = CommandEffect.Destructive, Tags = new[] { "scenes" })]
        public static AuthoringResult OpenScene(
            [CliArg("path", "Scene path relative to the authoring root (default Assets/); the Assets/ prefix and the .unity extension are optional.", Required = true)] string path,
            [CliArg("additive", "Open additively alongside currently open scenes instead of replacing them.", DefaultValue = false)] bool additive = false,
            [CliArg("confirm", "Must be true to discard unsaved changes in currently open scenes (non-additive mode replaces them all); without it the command refuses (destructive guard, discarded edits are not recoverable).")] bool confirm = false)
        {
            GuardNotPlaying("open_scene");

            var normalized = ResolveScenePath(path);
            if (string.IsNullOrEmpty(AssetDatabase.AssetPathToGUID(normalized)))
                throw new InvalidOperationException($"No scene asset at '{normalized}'.");

            if (!additive)
                GuardNoDirtyScenes("open_scene", confirm);

            var mode = additive ? OpenSceneMode.Additive : OpenSceneMode.Single;
            var scene = EditorSceneManager.OpenScene(normalized, mode);
            if (!scene.IsValid())
                throw new InvalidOperationException($"Failed to open scene '{normalized}'.");

            return DescribeSceneAsset(normalized);
        }

        [CliCommand("save_scene", "Save an open scene. Saves the active scene when no path is given.", Effect = CommandEffect.Destructive, Tags = new[] { "scenes" })]
        public static AuthoringResult SaveScene(
            [CliArg("path", "Path of the open scene to save (authoring-root relative; Assets/ prefix and .unity optional). Omit to save the active scene.")] string path = null)
        {
            GuardNotPlaying("save_scene");

            var scene = string.IsNullOrEmpty(path)
                ? EditorSceneManager.GetActiveScene()
                : FindOpenScene(ResolveScenePath(path));

            if (!scene.IsValid() || !scene.isLoaded)
                throw new InvalidOperationException(
                    string.IsNullOrEmpty(path)
                        ? "No valid active scene to save."
                        : $"Scene '{path}' is not open.");

            // An untitled/never-saved scene has an empty path. SaveScene(scene) with no explicit path
            // would either trigger a modal "Save Scene" dialog (hangs a headless editor) or fail
            // non-deterministically. Refuse up front with a recoverable error so the caller picks a path.
            if (string.IsNullOrEmpty(scene.path))
                throw new InvalidOperationException(
                    $"Scene '{scene.name}' has never been saved (no path). " +
                    "Create or save it with an explicit path first (create_scene <path>) — no scene state was changed.");

            if (!EditorSceneManager.SaveScene(scene))
                throw new InvalidOperationException($"Failed to save scene '{scene.name}'.");

            AssetDatabase.Refresh();
            return DescribeSceneAsset(scene.path);
        }

        [CliCommand("save_all", "Save all open scenes that have unsaved changes.", Effect = CommandEffect.Destructive, Tags = new[] { "scenes" })]
        public static object SaveAll()
        {
            GuardNotPlaying("save_all");

            // SaveOpenScenes saves every loaded, dirty scene. A dirty untitled scene (empty path) would
            // make it pop a modal "Save Scene" dialog, which hangs a headless editor. Fail fast with a
            // recoverable error before saving anything so the caller saves that scene with an explicit path.
            var dirty = OpenScenes().Where(s => s.isDirty).ToList();
            var untitled = dirty.Where(s => string.IsNullOrEmpty(s.path)).Select(s => s.name).ToList();
            if (untitled.Count > 0)
                throw new InvalidOperationException(
                    $"Cannot save all: {untitled.Count} dirty scene(s) have never been saved ({string.Join(", ", untitled)}). " +
                    "Save each with an explicit path first (create_scene <path>) — no scenes were saved.");

            // Report which scenes it touched.
            var dirtyBefore = dirty.Select(s => s.path).ToList();

            var saved = EditorSceneManager.SaveOpenScenes();
            if (!saved && dirtyBefore.Count > 0)
                throw new InvalidOperationException("Failed to save one or more open scenes.");

            AssetDatabase.Refresh();
            return new { saved, scenes = dirtyBefore };
        }

        #endregion

        #region Inspect / Active

        [CliCommand("list_open_scenes", "List all currently open scenes with their load/active/dirty state.", Effect = CommandEffect.ReadOnly, Tags = new[] { "scenes" })]
        public static object ListOpenScenes()
        {
            // Read-only; safe in play mode, so no guard here.
            var active = SceneManager.GetActiveScene();
            var scenes = OpenScenes()
                .Select(s => new
                {
                    name = s.name,
                    path = s.path,
                    isLoaded = s.isLoaded,
                    isDirty = s.isDirty,
                    isActive = s.handle == active.handle,
                    rootCount = s.isLoaded ? s.rootCount : 0
                })
                .ToList();

            return new { count = scenes.Count, scenes };
        }

        [CliCommand("set_active_scene", "Set which open scene is the active scene (new objects are created in the active scene).", Effect = CommandEffect.Stateful, Tags = new[] { "scenes" })]
        public static AuthoringResult SetActiveScene(
            [CliArg("path", "Path of an already-open scene to make active (authoring-root relative; Assets/ prefix and .unity optional).", Required = true)] string path)
        {
            GuardNotPlaying("set_active_scene");

            var normalized = ResolveScenePath(path);
            var scene = FindOpenScene(normalized);
            if (!scene.IsValid() || !scene.isLoaded)
                throw new InvalidOperationException($"Scene '{path}' is not open; open it before making it active.");

            if (!SceneManager.SetActiveScene(scene))
                throw new InvalidOperationException($"Failed to set '{normalized}' as the active scene.");

            return DescribeSceneAsset(scene.path);
        }

        [CliCommand("get_scene_hierarchy", "Read an open scene or a subtree of a scene or Prefab. Limit depth and omit components to reduce the response.", Effect = CommandEffect.ReadOnly, Tags = new[] { "scenes" })]
        public static SceneHierarchy GetSceneHierarchy(
            [CliArg("path", "Open scene path. Defaults to the active scene. Cannot be combined with root.")] string path = null,
            [CliArg("root", "Scene GameObject or Prefab reference, e.g. /Canvas/Panel or Assets/Panel.prefab:/Panel/Button.", StrictInput = true)] ObjectRef root = null,
            [CliArg("depth", "Child levels below each root. 0 returns only roots. Omit for all levels.", StrictInput = true)] int? depth = null,
            [CliArg("include_components", "List component type names on returned nodes.", StrictInput = true)] bool includeComponents = true)
        {
            if (depth < 0)
                throw new ArgumentException("depth must be non-negative.");
            if (root != null && !string.IsNullOrEmpty(path))
                throw new ArgumentException("Specify either path or root, not both.");

            if (root != null)
            {
                if (!ObjectResolver.TryResolve(root, out var obj, out var error, requireUniquePath: true))
                    throw new ArgumentException(error);
                if (!(obj is GameObject go))
                    throw new ArgumentException("root must resolve to a scene GameObject or a Prefab.");

                var asset = EditorUtility.IsPersistent(go);
                var hierarchy = asset ? DescribePrefab(go) : DescribeOpenScene(go.scene);
                var fullPath = ObjectResolver.GetHierarchyPath(go);
                hierarchy.Roots.Add(BuildNode(go, fullPath, depth, includeComponents));
                return hierarchy;
            }

            var scene = string.IsNullOrEmpty(path)
                ? SceneManager.GetActiveScene()
                : FindOpenScene(ResolveScenePath(path));
            var snapshot = DescribeOpenScene(scene, path);
            foreach (var go in scene.GetRootGameObjects())
                snapshot.Roots.Add(BuildNode(go, "/" + go.name, depth, includeComponents));
            return snapshot;
        }

        static SceneHierarchy DescribeOpenScene(Scene scene, string path = null)
        {
            if (!scene.IsValid() || !scene.isLoaded)
                throw new InvalidOperationException(
                    string.IsNullOrEmpty(path)
                        ? "No valid active scene to read."
                        : $"Scene '{path}' is not open.");

            return new SceneHierarchy
            {
                SceneName = scene.name,
                ScenePath = scene.path,
                IsDirty = scene.isDirty,
                IsActive = scene.handle == SceneManager.GetActiveScene().handle
            };
        }

        static SceneHierarchy DescribePrefab(GameObject go)
        {
            // For a nested instance report the containing Prefab, not the nested source.
            var path = AssetDatabase.GetAssetPath(go.transform.root.gameObject);
            if (string.IsNullOrEmpty(path) || !path.EndsWith(".prefab", StringComparison.OrdinalIgnoreCase))
                throw new ArgumentException("root must resolve to a scene GameObject or a Prefab.");
            return new SceneHierarchy
            {
                SceneName = Path.GetFileNameWithoutExtension(path),
                ScenePath = path
            };
        }

        #endregion

        #region Build settings

        [CliCommand("add_scene_to_build", "Add a scene to the Build Settings scene list (idempotent). Optionally enable it.", Effect = CommandEffect.Destructive, Tags = new[] { "scenes", "build/settings" })]
        public static object AddSceneToBuild(
            [CliArg("path", "Scene path to add (authoring-root relative; Assets/ prefix and .unity optional).", Required = true)] string path,
            [CliArg("enabled", "Whether the scene is enabled in the build list.", DefaultValue = true)] bool enabled = true)
        {
            GuardNotPlaying("add_scene_to_build");

            var normalized = ResolveScenePath(path);
            if (string.IsNullOrEmpty(AssetDatabase.AssetPathToGUID(normalized)))
                throw new InvalidOperationException($"No scene asset at '{normalized}'.");

            var scenes = EditorBuildSettings.scenes.ToList();
            var existing = scenes.FindIndex(s => PathsEqual(s.path, normalized));
            if (existing >= 0)
            {
                // Idempotent: just reconcile the enabled flag.
                if (scenes[existing].enabled != enabled)
                    scenes[existing] = new EditorBuildSettingsScene(normalized, enabled);
            }
            else
            {
                scenes.Add(new EditorBuildSettingsScene(normalized, enabled));
            }

            EditorBuildSettings.scenes = scenes.ToArray();
            return new { path = normalized, enabled, buildIndex = SceneUtility.GetBuildIndexByScenePath(normalized), count = scenes.Count };
        }

        [CliCommand("remove_scene_from_build", "Remove a scene from the Build Settings scene list (idempotent).", Effect = CommandEffect.Destructive, Tags = new[] { "scenes", "build/settings" })]
        public static object RemoveSceneFromBuild(
            [CliArg("path", "Scene path to remove (authoring-root relative; Assets/ prefix and .unity optional).", Required = true)] string path,
            [CliArg("confirm", "Must be true to remove the scene from the build list; without it the command refuses (destructive guard — a stripped-from-build scene silently breaks scene-index-based loads).")] bool confirm = false)
        {
            GuardNotPlaying("remove_scene_from_build");

            if (!confirm)
                throw new ArgumentException("Refusing to remove a scene from the build list. Pass confirm=true to remove it (build-settings changes are saved immediately).");

            var normalized = ResolveScenePath(path);
            var scenes = EditorBuildSettings.scenes.ToList();
            var removed = scenes.RemoveAll(s => PathsEqual(s.path, normalized));
            EditorBuildSettings.scenes = scenes.ToArray();
            return new { path = normalized, removed = removed > 0, count = scenes.Count };
        }

        #endregion

        #region Helpers

        /// <summary>
        /// Refuse a mutating scene op while entering or in play mode. We deliberately throw a
        /// recoverable <see cref="InvalidOperationException"/> *before* touching any state, so the
        /// command surfaces as a clean failure rather than leaving the scene manager inconsistent.
        /// </summary>
        private static void GuardNotPlaying(string command)
        {
            if (EditorApplication.isPlayingOrWillChangePlaymode)
                throw new InvalidOperationException(
                    $"'{command}' cannot run while the editor is in (or entering) play mode. " +
                    "Exit play mode (editor_stop) and retry — no scene state was changed.");
        }

        /// <summary>
        /// Refuse a scene-replacing command while any open scene has unsaved changes. Scripted
        /// OpenScene(NewSceneMode.Single) / NewScene(NewSceneMode.Single) discard them with no
        /// dialog and no Undo recovery — the exact destructive path this guard closes. Callers
        /// pass <paramref name="confirm"/> so an explicit opt-in can proceed deliberately.
        /// Additive variants never replace open scenes and skip this guard.
        /// </summary>
        private static void GuardNoDirtyScenes(string command, bool confirm)
        {
            if (confirm)
                return;

            var dirty = OpenScenes().Where(s => s.isDirty).Select(s => s.name).ToList();
            if (dirty.Count > 0)
                throw new ArgumentException(
                    $"'{command}' would replace open scene(s) with unsaved changes: {string.Join(", ", dirty)}. " +
                    "Save them first (save_scene / save_all) or pass confirm=true to discard — discarded edits are not recoverable.");
        }

        /// <summary>
        /// Map the create_scene <c>template</c> argument to a <see cref="NewSceneSetup"/>. "empty"
        /// (or a null/blank value) keeps the historical blank-scene behavior; "default" seeds Unity's
        /// built-in "3D" template (Main Camera tagged MainCamera + Directional Light). An unknown value
        /// throws a recoverable <see cref="ArgumentException"/> listing the valid options.
        /// </summary>
        private static NewSceneSetup ResolveSceneSetup(string template)
        {
            // Treat a null/blank template as the default ("empty") for parity with an omitted argument.
            var value = string.IsNullOrWhiteSpace(template) ? TemplateEmpty : template.Trim();

            if (string.Equals(value, TemplateEmpty, StringComparison.OrdinalIgnoreCase))
                return NewSceneSetup.EmptyScene;
            if (string.Equals(value, TemplateDefault, StringComparison.OrdinalIgnoreCase))
                return NewSceneSetup.DefaultGameObjects;

            throw new ArgumentException(
                $"Unknown template '{template}'. Valid values: '{TemplateEmpty}', '{TemplateDefault}'.");
        }

        /// <summary>Resolve an agent path through the sandbox and normalize it to a "*.unity" asset path.</summary>
        internal static string ResolveScenePath(string path)
        {
            var normalized = ProjectPaths.Resolve(path, out var error);
            if (normalized == null)
                throw new ArgumentException(error);

            if (!normalized.EndsWith(SceneExtension, StringComparison.OrdinalIgnoreCase))
                normalized += SceneExtension;

            return normalized;
        }

        /// <summary>Create the scene's parent folder chain if missing (mirrors FolderCommands).</summary>
        private static void EnsureParentFolder(string scenePath)
        {
            var parent = Path.GetDirectoryName(scenePath)?.Replace('\\', '/');
            if (string.IsNullOrEmpty(parent) || AssetDatabase.IsValidFolder(parent))
                return;

            CreateFolderRecursive(parent);
        }

        private static void CreateFolderRecursive(string assetsPath)
        {
            if (AssetDatabase.IsValidFolder(assetsPath))
                return;

            var parent = Path.GetDirectoryName(assetsPath)?.Replace('\\', '/');
            var name = Path.GetFileName(assetsPath);
            if (string.IsNullOrEmpty(parent) || string.IsNullOrEmpty(name))
                throw new ArgumentException($"Invalid folder path '{assetsPath}'.");

            if (!AssetDatabase.IsValidFolder(parent))
                CreateFolderRecursive(parent);

            AssetDatabase.CreateFolder(parent, name);
        }

        /// <summary>Build the canonical identity envelope for a scene asset path.</summary>
        private static AuthoringResult DescribeSceneAsset(string scenePath)
        {
            var asset = AssetDatabase.LoadAssetAtPath<SceneAsset>(scenePath);
            var result = ObjectResolver.Describe(asset) ?? new AuthoringResult { Type = nameof(SceneAsset) };
            result.AssetPath = scenePath;
            return result;
        }

        /// <summary>Enumerate every open scene (loaded or not) by index.</summary>
        private static IEnumerable<Scene> OpenScenes()
        {
            for (int i = 0; i < SceneManager.sceneCount; i++)
                yield return SceneManager.GetSceneAt(i);
        }

        /// <summary>Find an open scene by its (normalized) asset path. Returns an invalid Scene when not open.</summary>
        private static Scene FindOpenScene(string normalizedPath)
        {
            foreach (var scene in OpenScenes())
            {
                if (PathsEqual(scene.path, normalizedPath))
                    return scene;
            }

            return default;
        }

        private static bool PathsEqual(string a, string b) =>
            string.Equals(a, b, StringComparison.OrdinalIgnoreCase);

        private static SceneHierarchyNode BuildNode(GameObject go, string hierarchyPath, int? depth, bool includeComponents)
        {
            var node = new SceneHierarchyNode
            {
                Name = go.name,
                InstanceId = PipelineUtils.GetObjectId(go),
                HierarchyPath = hierarchyPath,
                ActiveSelf = go.activeSelf,
                Components = !includeComponents ? null : go.GetComponents<Component>()
                    // A missing/broken script serializes as a null component; skip it rather than NRE.
                    .Where(c => c != null)
                    .Select(c => c.GetType().Name)
                    .ToList()
            };

            var transform = go.transform;
            if (depth == 0)
            {
                if (transform.childCount > 0)
                    node.ChildCount = transform.childCount;
                return node;
            }

            for (int i = 0; i < transform.childCount; i++)
            {
                var child = transform.GetChild(i).gameObject;
                node.Children.Add(BuildNode(child, hierarchyPath + "/" + child.name, depth - 1, includeComponents));
            }

            return node;
        }

        #endregion
    }
}
#endif
