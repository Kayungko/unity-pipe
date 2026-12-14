#if UNITY_EDITOR
using System;
using System.Collections.Generic;
using System.Linq;
using Unity.Pipeline.Models;
using UnityEditor;
using UnityEngine;
using UnityEngine.SceneManagement;
using Object = UnityEngine.Object;

namespace Unity.Pipeline.Editor.Authoring
{
    /// <summary>
    /// Resolves an agent-supplied <see cref="ObjectRef"/> handle to a live UnityEngine.Object, and
    /// describes any object back into a canonical <see cref="AuthoringResult"/> identity.
    /// Backed by GlobalObjectId, which addresses both assets (GUID + fileId) and scene objects.
    /// </summary>
    public static class ObjectResolver
    {
        /// <summary>
        /// Try to resolve a handle to a loaded object. Returns false with an <paramref name="error"/>
        /// when the handle is empty or does not resolve.
        /// </summary>
        /// <param name="handle">The agent-supplied object reference.</param>
        /// <param name="obj">The resolved object, or null on failure.</param>
        /// <param name="error">A human-readable reason on failure, or null on success.</param>
        /// <returns>True if the handle resolved.</returns>
        public static bool TryResolve(ObjectRef handle, out Object obj, out string error)
            => TryResolve(handle, out obj, out error, requireUniquePath: false);

        internal static bool TryResolve(ObjectRef handle, out Object obj, out string error, bool requireUniquePath)
        {
            obj = null;
            error = null;

            if (handle == null || handle.IsEmpty)
            {
                error = "Empty object reference.";
                return false;
            }

            // 1. Canonical GlobalObjectId.
            if (!string.IsNullOrEmpty(handle.GlobalId))
            {
                if (!GlobalObjectId.TryParse(handle.GlobalId, out var gid))
                {
                    error = $"Invalid globalId '{handle.GlobalId}'.";
                    return false;
                }

                obj = GlobalObjectId.GlobalObjectIdentifierToObjectSlow(gid);
                if (obj != null)
                    return true;

                error = $"globalId '{handle.GlobalId}' did not resolve to a loaded object.";
                return false;
            }

            // 2. Asset path. Explicit "Assets/"/"Packages/"-rooted paths load as-is; a bare relative
            // path (e.g. "Materials/Floor.mat") is normalized under the authoring root first. If it
            // does not resolve to an asset, fall back to a hierarchy lookup so dotted GameObject names
            // (e.g. "Cube.001") still resolve, and report every strategy that was tried.
            if (!string.IsNullOrEmpty(handle.Path))
            {
                var raw = handle.Path;
                if (TrySplitPrefabPath(raw, out var prefabPath, out var childPath))
                {
                    var path = IsExplicitlyRooted(prefabPath) ? prefabPath : ProjectPaths.Resolve(prefabPath, out _);
                    var root = string.IsNullOrEmpty(path) ? null : AssetDatabase.LoadAssetAtPath<GameObject>(path);
                    if (root == null)
                    {
                        error = $"No prefab asset at '{prefabPath}'.";
                        return false;
                    }

                    obj = FindPrefabChild(root, childPath, out error);
                    return obj != null;
                }

                var explicitlyRooted = IsExplicitlyRooted(raw);
                var assetPath = raw;
                if (!explicitlyRooted)
                {
                    var resolved = ProjectPaths.Resolve(raw, out _);
                    if (!string.IsNullOrEmpty(resolved))
                        assetPath = resolved;
                }

                obj = AssetDatabase.LoadMainAssetAtPath(assetPath);
                if (obj != null)
                    return true;

                if (explicitlyRooted)
                {
                    error = $"No asset at path '{raw}'.";
                    return false;
                }

                // A bare relative string may actually be a scene hierarchy path with a dotted name.
                var go = FindByHierarchyPath(raw, requireUniquePath, out error);
                if (error != null)
                    return false;
                if (go != null)
                {
                    obj = go;
                    return true;
                }

                error = $"Could not resolve '{raw}': no asset at '{assetPath}', no GameObject at hierarchy path '{raw}'.";
                return false;
            }

            // 3. GUID (+ optional fileId for sub-assets).
            if (!string.IsNullOrEmpty(handle.Guid))
            {
                var path = AssetDatabase.GUIDToAssetPath(handle.Guid);
                if (string.IsNullOrEmpty(path))
                {
                    error = $"Unknown GUID '{handle.Guid}'.";
                    return false;
                }

                if (handle.FileId.HasValue)
                {
                    foreach (var candidate in AssetDatabase.LoadAllAssetsAtPath(path))
                    {
                        if (candidate != null &&
                            AssetDatabase.TryGetGUIDAndLocalFileIdentifier(candidate, out _, out long localId) &&
                            localId == handle.FileId.Value)
                        {
                            obj = candidate;
                            return true;
                        }
                    }

                    error = $"No sub-asset with fileId {handle.FileId} in '{path}'.";
                    return false;
                }

                obj = AssetDatabase.LoadMainAssetAtPath(path);
                if (obj != null)
                    return true;

                error = $"Could not load asset '{path}'.";
                return false;
            }

            // 4. Instance id (loaded/scene object).
            if (handle.InstanceId.HasValue)
            {
                obj = PipelineUtils.IdToObject(handle.InstanceId.Value);
                if (obj != null)
                    return true;

                error = $"No loaded object with instanceId {handle.InstanceId}.";
                return false;
            }

            // 5. Scene hierarchy path.
            if (!string.IsNullOrEmpty(handle.HierarchyPath))
            {
                var go = FindByHierarchyPath(handle.HierarchyPath, requireUniquePath, out error);
                if (error != null)
                    return false;
                if (go != null)
                {
                    obj = go;
                    return true;
                }

                error = $"No GameObject at hierarchy path '{handle.HierarchyPath}'.";
                return false;
            }

            error = "Empty object reference.";
            return false;
        }

        /// <summary>
        /// Produce the canonical identity for an object (assets get path/guid/fileId; loaded objects
        /// get instanceId/hierarchyPath). Returns null for a null object.
        /// </summary>
        /// <param name="obj">The object to describe.</param>
        /// <returns>The object's canonical identity, or null if <paramref name="obj"/> is null.</returns>
        public static AuthoringResult Describe(Object obj)
        {
            if (obj == null)
                return null;

            var result = new AuthoringResult { Type = obj.GetType().Name };

            var assetPath = AssetDatabase.GetAssetPath(obj);
            if (!string.IsNullOrEmpty(assetPath))
            {
                result.AssetPath = assetPath;
                if (AssetDatabase.TryGetGUIDAndLocalFileIdentifier(obj, out var guid, out long localId))
                {
                    result.Guid = guid;
                    result.FileId = localId;
                }
            }
            else
            {
                result.InstanceId = PipelineUtils.GetObjectId(obj);
                var go = obj as GameObject ?? (obj as Component)?.gameObject;
                if (go != null)
                    result.HierarchyPath = GetHierarchyPath(go);
            }

            // Not every object has a global id (e.g. transient objects); ignore failures.
            try
            {
                result.GlobalId = GlobalObjectId.GetGlobalObjectIdSlow(obj).ToString();
            }
            catch
            {
                // leave GlobalId null
            }

            return result;
        }

        /// <summary>True when a path is explicitly rooted at "Assets/" or "Packages/" (or is exactly one of those).</summary>
        private static bool IsExplicitlyRooted(string path) =>
            path == "Assets" || path == "Packages"
            || path.StartsWith("Assets/", System.StringComparison.Ordinal)
            || path.StartsWith("Packages/", System.StringComparison.Ordinal);

        internal static bool TrySplitPrefabPath(string path, out string assetPath, out string childPath)
        {
            assetPath = childPath = null;
            var separator = path?.IndexOf(".prefab:", StringComparison.OrdinalIgnoreCase) ?? -1;
            if (separator < 0)
                return false;

            assetPath = path.Substring(0, separator + ".prefab".Length);
            childPath = path.Substring(assetPath.Length + 1);
            return true;
        }

        internal static GameObject FindPrefabChild(GameObject root, string childPath, out string error)
        {
            error = null;
            var relative = (childPath ?? string.Empty).Trim('/');
            if (relative == root.name || string.IsNullOrEmpty(relative))
                return root;

            var current = root.transform;
            if (relative.StartsWith(root.name + "/", StringComparison.Ordinal))
                relative = relative.Substring(root.name.Length + 1);
            foreach (var segment in relative.Split('/'))
            {
                Transform match = null;
                foreach (Transform child in current)
                {
                    if (child.name != segment)
                        continue;
                    if (match != null)
                    {
                        error = $"Prefab path '{childPath}' is ambiguous at '{segment}'.";
                        return null;
                    }
                    match = child;
                }

                if (match == null)
                {
                    error = $"No child '{segment}' in prefab path '{childPath}'.";
                    return null;
                }
                current = match;
            }
            return current.gameObject;
        }

        // Follow every matching branch. Transform.Find would discard later siblings
        // before we can compare the rest of the requested path.
        internal static IEnumerable<GameObject> MatchPath(IEnumerable<GameObject> roots, string path)
        {
            var parts = path.Trim('/').Split('/');
            if (parts.Any(string.IsNullOrEmpty))
                return Enumerable.Empty<GameObject>();

            var matches = roots.Where(go => go.name == parts[0]).ToList();
            for (int i = 1; i < parts.Length && matches.Count > 0; i++)
            {
                var children = new List<GameObject>();
                foreach (var parent in matches)
                {
                    foreach (Transform child in parent.transform)
                        if (child.name == parts[i])
                            children.Add(child.gameObject);
                }
                matches = children;
            }
            return matches;
        }

        internal static IEnumerable<GameObject> OpenSceneRoots(string scenePath = null)
        {
            bool found = false;
            for (int i = 0; i < SceneManager.sceneCount; i++)
            {
                var scene = SceneManager.GetSceneAt(i);
                if (!scene.isLoaded || (scenePath != null &&
                    !string.Equals(scene.path, scenePath, StringComparison.OrdinalIgnoreCase)))
                    continue;
                found = true;
                foreach (var go in scene.GetRootGameObjects())
                    yield return go;
            }
            if (!found && scenePath != null)
                throw new ArgumentException($"Scene '{scenePath}' is not open.");
        }

        private static GameObject FindByHierarchyPath(string path, bool requireUnique, out string error)
        {
            error = null;
            // Preserve first-branch lookup for legacy callers outside precise authoring.
            if (!requireUnique)
            {
                var parts = path.Trim('/').Split('/');
                foreach (var root in OpenSceneRoots())
                {
                    if (root.name != parts[0])
                        continue;
                    var node = root.transform;
                    for (int i = 1; i < parts.Length && node != null; i++)
                        node = node.Find(parts[i]);
                    if (node != null)
                        return node.gameObject;
                }
                return null;
            }

            var candidates = MatchPath(OpenSceneRoots(), path).Take(2).ToArray();
            if (candidates.Length < 2)
                return candidates.FirstOrDefault();

            error = $"Ambiguous hierarchy path '{path}'. Use resolve_target to select a specific object.";
            return null;
        }

        internal static string GetHierarchyPath(GameObject go)
        {
            var sb = new System.Text.StringBuilder(go.name);
            var parent = go.transform.parent;
            while (parent != null)
            {
                sb.Insert(0, parent.name + "/");
                parent = parent.parent;
            }

            return "/" + sb;
        }
    }
}
#endif
