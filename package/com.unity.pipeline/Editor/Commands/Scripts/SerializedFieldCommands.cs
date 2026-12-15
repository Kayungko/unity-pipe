#if UNITY_EDITOR
using System;
using System.Collections.Generic;
using System.Linq;
using System.Text;
using Newtonsoft.Json.Linq;
using Unity.Pipeline.Commands;
using Unity.Pipeline.Editor.Authoring;
using Unity.Pipeline.Editor.Commands.GameObjects;
using Unity.Pipeline.Models;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;
using Object = UnityEngine.Object;

namespace Unity.Pipeline.Editor.Commands.Scripts
{
    /// <summary>
    /// Read and write serialized ([SerializeField] / public) fields on a component or asset through
    /// Unity's <see cref="SerializedObject"/> model (CLI-195).
    ///
    /// Why SerializedObject and not plain reflection: it honours Unity's serialization rules (private
    /// [SerializeField] fields, property drawers, prefab overrides), marks the object dirty correctly,
    /// and integrates with Undo. Writes are wrapped in an <see cref="AuthoringUndoScope"/> so an
    /// agent's change reverts as one step.
    ///
    /// Field addressing uses Unity's native SerializedProperty path syntax, so array elements are
    /// reachable directly: "myArray.Array.data[2]" sets the third element; "myArray.Array.size" sets
    /// the array length. Nested fields use dotted paths ("settings.speed").
    /// </summary>
    static class SerializedFieldCommands
    {
        [CliCommand("set_serialized_field",
            "Set a serialized field on a component/asset. Supports primitives, enums, Vector/Color/Rect/Bounds, " +
            "object references (value = an ObjectRef: asset by guid/fileId/path or scene object by instanceId/hierarchyPath), " +
            "and array elements via 'name.Array.data[i]' (or 'name.Array.size' to resize).",
            Effect = CommandEffect.Stateful, Tags = new[] { "scripts", "gameobjects/components" })]
        public static AuthoringResult SetSerializedField(
            [CliArg("target", "Reference to the component or asset to modify (globalId/path/guid/instanceId/hierarchyPath). May be a GameObject when 'component' is given.", Required = true)] ObjectRef target,
            [CliArg("field", "SerializedProperty path, e.g. 'speed', 'settings.speed', or 'waypoints.Array.data[0]'.", Required = true)] string field,
            [CliArg("value", "JSON value to assign. For object references pass an ObjectRef object (or null to clear). For enums pass the value name.", Required = true, ArbitraryKeys = true)] JToken value,
            [CliArg("component", "Component type name on the target GameObject (e.g. 'Rigidbody'). Use when 'target' is a GameObject; omit when 'target' is already a component handle.")] string component = null,
            [CliArg("enum_mode", "Numeric enum interpretation: index (default) or underlying value. Applies to nested fields.", Choices = new[] { "index", "value" })] string enumMode = "index")
        {
            if (target == null || target.IsEmpty)
                throw new ArgumentException("set_serialized_field 'target' is required.");
            if (string.IsNullOrWhiteSpace(field))
                throw new ArgumentException("set_serialized_field 'field' is required.");

            var obj = ResolveSerializable(target, component);
            if (obj is Component && EditorUtility.IsPersistent(obj)
                && AssetDatabase.GetAssetPath(obj).EndsWith(".prefab", StringComparison.OrdinalIgnoreCase))
                throw new ArgumentException("Use set_prefab_serialized_field for a component in a prefab asset.");

            using (var so = new SerializedObject(obj))
            {
                var prop = so.FindProperty(field);
                if (prop == null)
                    throw new ArgumentException(
                        $"Field '{field}' was not found on '{obj.GetType().Name}'. " +
                        "Use a SerializedProperty path (e.g. 'speed', 'settings.speed', 'items.Array.data[0]').");

                SerializedPropertyConverter.SetValue(prop, value, ParseEnumMode(enumMode));
                using (new AuthoringUndoScope($"Set {field}"))
                {
                    Undo.RegisterCompleteObjectUndo(obj, $"Set {field}");
                    so.ApplyModifiedProperties();
                    EditorUtility.SetDirty(obj);
                }
            }

            var result = ObjectResolver.Describe(obj) ?? new AuthoringResult { Type = obj.GetType().Name };
            return result;
        }

        [CliCommand("set_prefab_serialized_field", "Edit and save a field on a Prefab component in isolated Prefab contents.", Effect = CommandEffect.Destructive, Tags = new[] { "scripts", "prefabs" })]
        public static AuthoringResult SetPrefabSerializedField(
            [CliArg("target", "Prefab asset path and child, e.g. Assets/UI.prefab:Root/Child.", Required = true)] string target,
            [CliArg("component", "Component type on the Prefab object.", Required = true)] string component,
            [CliArg("field", "Unity SerializedProperty path.", Required = true)] string field,
            [CliArg("value", "JSON value to write.", Required = true, ArbitraryKeys = true)] JToken value,
            [CliArg("enum_mode", "Numeric enum interpretation: index (default) or underlying value. Applies to nested fields.", Choices = new[] { "index", "value" })] string enumMode = "index")
        {
            var useEnumValue = ParseEnumMode(enumMode);
            if (!ObjectResolver.TrySplitPrefabPath(target, out var path, out var childPath))
                throw new ArgumentException("Use a path such as 'Assets/UI.prefab:Root/Child' for target.");
            var assetPath = ProjectPaths.Resolve(path, out var error);
            if (assetPath == null)
                throw new ArgumentException(error);
            if (AssetDatabase.LoadAssetAtPath<GameObject>(assetPath) == null)
                throw new ArgumentException($"No Prefab at '{assetPath}'.");

            var root = PrefabUtility.LoadPrefabContents(assetPath);
            try
            {
                var node = ObjectResolver.FindPrefabChild(root, childPath, out error);
                if (node == null)
                    throw new ArgumentException(error);
                var obj = ResolveSerializable(new ObjectRef { InstanceId = PipelineUtils.GetObjectId(node) }, component);
                using (var data = new SerializedObject(obj))
                {
                    var property = data.FindProperty(field);
                    if (property == null)
                        throw new ArgumentException($"Field '{field}' was not found on '{obj.GetType().Name}'.");
                    SerializedPropertyConverter.SetValue(property, value, useEnumValue);
                    data.ApplyModifiedPropertiesWithoutUndo();
                }
                PrefabUtility.SaveAsPrefabAsset(root, assetPath, out var saved);
                if (!saved)
                    throw new InvalidOperationException($"Failed to save '{assetPath}'.");
            }
            finally
            {
                PrefabUtility.UnloadPrefabContents(root);
            }

            var persistent = ResolveSerializable(new ObjectRef { Path = $"{assetPath}:{childPath}" }, component);
            return ObjectResolver.Describe(persistent);
        }

        [CliCommand("set_serialized_fields",
            "Preflight or apply guarded changes to one component from resolve_target. Scene edits require a separate save_scene. Prefab edits save and reload the named asset.",
            Effect = CommandEffect.Destructive, Tags = new[] { "scripts", "gameobjects/components", "prefabs" })]
        public static object SetSerializedFields(
            [CliArg("target", "Verified component GlobalObjectId from resolve_target.", Required = true, StrictInput = true)] string target,
            [CliArg("changes", "Nonempty array of {field, expected, value}. Use scalar paths or reference IDs.", Required = true, ArbitraryKeys = true)] JArray changes,
            [CliArg("prefab", "Required only for a saved Prefab component. Path of the containing asset to save.", StrictInput = true)] string prefab = null,
            [CliArg("dry_run", "Validate all changes without applying them. Pass false to commit.", StrictInput = true)] bool dryRun = true,
            [CliArg("enum_mode", "Numeric enum inputs use index or underlying value.", Choices = new[] { "index", "value" })] string enumMode = "index")
        {
            if (EditorApplication.isPlayingOrWillChangePlaymode)
                throw new InvalidOperationException("set_serialized_fields requires Edit Mode.");
            if (changes == null || changes.Count == 0)
                throw new ArgumentException("changes must contain at least one field.");
            var edit = new MultiFieldEdit(target, changes, dryRun, ParseEnumMode(enumMode));
            return edit.Run(prefab);
        }

        private static bool ParseEnumMode(string mode)
        {
            if (mode == "index") return false;
            if (mode == "value") return true;
            throw new ArgumentException("enum_mode must be 'index' or 'value'.", nameof(mode));
        }

        [CliCommand("get_serialized_fields",
            "Read serialized fields of a component/asset, or just m_Name of a GameObject. Returns each top-level field's name, type and value " +
            "(object references are returned as re-usable handles). Pass 'field' to read a single SerializedProperty path. " +
            "Pass format='value' to return just the value(s) — a token-efficient read for scalars.",
            Effect = CommandEffect.ReadOnly, Tags = new[] { "scripts", "gameobjects/components" })]
        public static object GetSerializedFields(
            [CliArg("target", "Reference to the component or asset to read (globalId/path/guid/instanceId/hierarchyPath). For a GameObject, omit 'component' only to read its own m_Name.", Required = true)] ObjectRef target,
            [CliArg("field", "Single SerializedProperty path (e.g. 'speed' or 'items.Array.data[0]'). Omit to read all top-level fields of a component or asset.")] string field = null,
            [CliArg("component", "Component type name on the target GameObject (e.g. 'Rigidbody'). Required on GameObjects except when reading their own m_Name. Omit for a component handle.")] string component = null,
            [CliArg("format", "Output shape. Omit (default) for a full descriptor per field {name,path,propertyType,isArray,arrayLength,value}; 'value' returns just the value(s): the raw value for a single 'field', or a {name: value} map for all fields.")] string format = null)
        {
            if (target == null || target.IsEmpty)
                throw new ArgumentException("get_serialized_fields 'target' is required.");

            // Value projection (AUTHAPI-21): drop the per-field descriptor and return only the value(s)
            // so a scalar read costs bytes, not an envelope. Anything other than 'value' is the default
            // descriptor form, so existing callers are unaffected.
            var valueOnly = string.Equals(format, "value", StringComparison.OrdinalIgnoreCase);

            var obj = ResolveSerializable(target, component, allowGameObjectNameRead: field == "m_Name");
            var so = new SerializedObject(obj);

            if (!string.IsNullOrWhiteSpace(field))
            {
                var prop = so.FindProperty(field);
                if (prop == null)
                    throw new ArgumentException($"Field '{field}' was not found on '{obj.GetType().Name}'.");

                if (valueOnly)
                    return SerializedPropertyConverter.GetValue(prop);

                return new
                {
                    type = obj.GetType().Name,
                    fields = new[] { DescribeProperty(prop) }
                };
            }

            // Each mode gets only its own container (the other stays null).
            var fields = valueOnly ? null : new List<object>();
            var values = valueOnly ? new Dictionary<string, object>() : null;
            var iterator = so.GetIterator();
            // enterChildren=true on the first MoveNext to step into the top level; then false to stay
            // at the top level and skip nested children (callers drill in via an explicit 'field').
            var enterChildren = true;
            while (iterator.NextVisible(enterChildren))
            {
                enterChildren = false;

                // m_Script is Unity's hidden back-reference to the MonoScript; not a user field.
                if (iterator.propertyPath == "m_Script")
                    continue;

                if (valueOnly)
                {
                    // Degrade per-field rather than failing the whole map read (mirrors
                    // get_component_properties' per-property guard in ComponentCommands).
                    try { values[iterator.name] = SerializedPropertyConverter.GetValue(iterator); }
                    catch (Exception ex) { values[iterator.name] = $"<error:{ex.Message}>"; }
                }
                else
                {
                    fields.Add(DescribeProperty(iterator));
                }
            }

            return valueOnly ? (object)values : new { type = obj.GetType().Name, fields };
        }

        /// <summary>
        /// Resolve a handle to an object that a SerializedObject can wrap: a Component or an asset.
        ///
        /// Two addressing forms (CLI-225):
        ///   * The handle already points at a Component (or asset) → use it directly. An optional
        ///     <paramref name="component"/> type name is validated against it as a guard.
        ///   * The handle points at a GameObject AND <paramref name="component"/> is given → look up
        ///     the matching component(s) on that GameObject. Exactly one match is used; MULTIPLE
        ///     same-type components are an error that lists each instanceId so the agent can re-address
        ///     by instanceId; zero matches is a clear error.
        ///
        /// A GameObject requires a component selector except for an explicit read of its own m_Name.
        /// Write callers always use the default, which requires a component.
        ///
        /// This mirrors <see cref="ComponentCommands.ResolveComponent"/>'s GO-path+type pattern, but
        /// deliberately errors on MULTIPLE matches (that helper returns the first) so a set/get never
        /// silently targets the wrong instance.
        /// </summary>
        private static Object ResolveSerializable(ObjectRef target, string component = null, bool allowGameObjectNameRead = false)
        {
            if (!ObjectResolver.TryResolve(target, out var obj, out var error, requireUniquePath: true))
                throw new ArgumentException($"Could not resolve target: {error}");

            // The handle already points at a specific Component: honour it directly. A 'component' here
            // is only a constraint to validate against, never a reason to re-fetch (which could pick a
            // different same-type instance and ignore the handle).
            if (obj is Component directComponent)
            {
                if (!string.IsNullOrWhiteSpace(component))
                {
                    var requestedType = TypeResolver.ResolveComponentType(component);
                    if (requestedType == null)
                        throw new ArgumentException($"Could not resolve component type '{component}'.");
                    if (!requestedType.IsInstanceOfType(directComponent))
                        throw new ArgumentException(
                            $"Target resolves to a {directComponent.GetType().Name}, which is not a '{requestedType.Name}'.");
                }

                return directComponent;
            }

            if (obj is GameObject go)
            {
                if (allowGameObjectNameRead && string.IsNullOrWhiteSpace(component))
                    return go;

                if (string.IsNullOrWhiteSpace(component))
                    throw new ArgumentException(
                        $"Target '{target}' is a GameObject. Pass --component <TypeName> to pick a component on it, " +
                        "or target a specific component directly (use its instanceId/globalId), " +
                        "to read or set serialized fields.");

                var componentType = TypeResolver.ResolveComponentType(component);
                if (componentType == null)
                    throw new ArgumentException($"Could not resolve component type '{component}'.");

                var matches = go.GetComponents(componentType).Where(c => c != null).ToArray();
                if (matches.Length == 0)
                    throw new ArgumentException(
                        $"GameObject '{go.name}' has no component of type '{componentType.Name}'.");

                if (matches.Length > 1)
                {
                    var sb = new StringBuilder();
                    sb.Append($"GameObject '{go.name}' has {matches.Length} components of type '{componentType.Name}'. ")
                      .Append("Use resolve_target to obtain a durable component target. Current instanceId values: ");
                    for (int i = 0; i < matches.Length; i++)
                    {
                        if (i > 0) sb.Append(", ");
                        sb.Append($"instanceId {PipelineUtils.GetObjectId(matches[i])}");
                    }
                    sb.Append('.');
                    throw new ArgumentException(sb.ToString());
                }

                return matches[0];
            }

            // Not a Component, not a GameObject — an asset (e.g. ScriptableObject) handled directly.
            // A 'component' filter is meaningless for an asset; reject it rather than silently ignore it
            // (a supplied component here signals a misrouted or misspelled request).
            if (!string.IsNullOrWhiteSpace(component))
                throw new ArgumentException(
                    $"Target '{target}' resolved to a {obj.GetType().Name} (an asset), which has no components. " +
                    "Omit --component when targeting an asset directly.");

            return obj;
        }

        private static object DescribeProperty(SerializedProperty prop)
        {
            if (prop.propertyType == SerializedPropertyType.Enum)
            {
                return new
                {
                    name = prop.name,
                    path = prop.propertyPath,
                    propertyType = prop.propertyType.ToString(),
                    isArray = false,
                    arrayLength = (int?)null,
                    value = SerializedPropertyConverter.GetValue(prop),
                    enumInfo = SerializedPropertyConverter.DescribeEnum(prop)
                };
            }
            return new
            {
                name = prop.name,
                path = prop.propertyPath,
                propertyType = prop.propertyType.ToString(),
                isArray = prop.isArray && prop.propertyType != SerializedPropertyType.String,
                arrayLength = (prop.isArray && prop.propertyType != SerializedPropertyType.String) ? prop.arraySize : (int?)null,
                value = SerializedPropertyConverter.GetValue(prop)
            };
        }
    }

    // The SerializedObject is the staging area. Never apply a partially converted
    // list or use Editor Undo as a substitute for restoring an on-disk asset.
    sealed class MultiFieldEdit
    {
        readonly string m_Target;
        readonly JArray m_Changes;
        readonly bool m_DryRun;
        readonly bool m_EnumValue;
        readonly JArray m_Results = new JArray();
        GameObject m_AssetRoot;
        GameObject m_Contents;

        internal MultiFieldEdit(string target, JArray changes, bool dryRun, bool enumValue)
        {
            m_Target = target;
            m_Changes = changes;
            m_DryRun = dryRun;
            m_EnumValue = enumValue;
        }

        internal object Run(string prefab)
        {
            var component = Resolve(m_Target) as Component;
            if (component == null)
                throw new ArgumentException("target must identify one component, not a GameObject or other asset.");

            if (!EditorUtility.IsPersistent(component))
            {
                var scene = component.gameObject.scene;
                if (prefab != null || !scene.isLoaded || string.IsNullOrEmpty(scene.path) ||
                    EditorSceneManager.IsPreviewScene(scene))
                    throw new ArgumentException("Scene targets require a saved, loaded scene and no prefab argument.");
                using (var data = new SerializedObject(component))
                {
                    bool changed = Stage(data);
                    if (!m_DryRun && changed)
                        ApplyScene(component, data);
                    return Result(scene.path, changed, false);
                }
            }

            if (string.IsNullOrWhiteSpace(prefab))
                throw new ArgumentException("A Prefab component requires an explicit prefab asset path.");
            var path = ProjectPaths.Resolve(prefab, out var error);
            if (path == null)
                throw new ArgumentException(error);
            m_AssetRoot = component.transform.root.gameObject;
            if (!path.EndsWith(".prefab", StringComparison.OrdinalIgnoreCase) ||
                path != AssetDatabase.GetAssetPath(m_AssetRoot))
                throw new ArgumentException("prefab must be the containing asset of the selected component.");
            if (PrefabStageUtility.GetCurrentPrefabStage()?.assetPath == path)
                throw new InvalidOperationException("Close the Prefab Stage for this asset before editing its source.");
            if (!AssetDatabase.IsOpenForEdit(path) || new System.IO.FileInfo(path).IsReadOnly)
                throw new InvalidOperationException($"Prefab '{path}' is read-only.");

            bool write = false;
            string backup = null;
            List<InstanceOverrides> instances = null;
            try
            {
                m_Contents = PrefabUtility.LoadPrefabContents(path);
                CheckScripts(m_Contents);
                var local = (Component)Map(component, m_AssetRoot, m_Contents);
                using (var data = new SerializedObject(local))
                {
                    bool changed = Stage(data);
                    if (m_DryRun || !changed)
                        return Result(path, changed, false);
                    data.ApplyModifiedPropertiesWithoutUndo();
                    RecordOverrides(local);
                    Verify(local);
                }

                instances = InstanceOverrides.Capture(path);
                backup = FileUtil.GetUniqueTempPathInProject();
                FileUtil.CopyFileOrDirectory(path, backup);
                if (!System.IO.File.Exists(backup) ||
                    !System.IO.File.ReadAllBytes(path).SequenceEqual(System.IO.File.ReadAllBytes(backup)))
                    throw new InvalidOperationException("Could not snapshot the Prefab before saving.");
                write = true;
                PrefabUtility.SaveAsPrefabAsset(m_Contents, path, out var saved);
                if (!saved)
                    throw new InvalidOperationException($"Could not save '{path}'.");
                Unload();
                // Re-resolve the original ID after import, even if an object with
                // the same name still occupies its old sibling position.
                var persistent = Resolve(m_Target) as Component;
                if (persistent == null || AssetDatabase.GetAssetPath(persistent) != path)
                    throw new InvalidOperationException("Target identity changed after saving.");
                m_AssetRoot = persistent.transform.root.gameObject;
                m_Contents = PrefabUtility.LoadPrefabContents(path);
                CheckScripts(m_Contents);
                Verify((Component)Map(persistent, m_AssetRoot, m_Contents));
                Unload();
                return Result(path, true, true);
            }
            catch (Exception failure) when (write)
            {
                Unload();
                try
                {
                    FileUtil.ReplaceFile(backup, path);
                    AssetDatabase.ImportAsset(path, ImportAssetOptions.ForceSynchronousImport | ImportAssetOptions.ForceUpdate);
                    foreach (var instance in instances)
                        instance.Restore();
                    if (!System.IO.File.ReadAllBytes(backup).SequenceEqual(System.IO.File.ReadAllBytes(path)))
                        throw new InvalidOperationException("Restored bytes differ.");
                }
                catch (Exception restore)
                {
                    var recovery = backup;
                    backup = null;
                    throw new InvalidOperationException($"Save failed ({failure.Message}). Restore failed ({restore.Message}). Original preserved at '{recovery}'.");
                }
                throw new InvalidOperationException($"Prefab restored after save failed: {failure.Message}", failure);
            }
            finally
            {
                Unload();
                if (backup != null)
                    FileUtil.DeleteFileOrDirectory(backup);
            }
        }

        // Reimport can run OnValidate/OnAfterDeserialize on a live instance.
        // Restoring only the asset may leave new overrides in an otherwise clean scene.
        // Include nested roots: FindAllInstancesOfPrefab only sees direct instances.
        sealed class InstanceOverrides
        {
            readonly GameObject m_Root;
            readonly PropertyModification[] m_Original;

            InstanceOverrides(GameObject root)
            {
                m_Root = root;
                m_Original = PrefabUtility.GetPropertyModifications(root) ?? Array.Empty<PropertyModification>();
            }

            internal static List<InstanceOverrides> Capture(string path)
            {
                var roots = new HashSet<GameObject>();
                foreach (var root in ObjectResolver.OpenSceneRoots())
                {
                    foreach (var t in root.GetComponentsInChildren<Transform>(true))
                    {
                        var node = t.gameObject;
                        if (!PrefabUtility.IsAnyPrefabInstanceRoot(node) ||
                            PrefabUtility.GetCorrespondingObjectFromSourceAtPath(node, path) == null)
                            continue;
                        var outer = PrefabUtility.GetOutermostPrefabInstanceRoot(node);
                        if (outer != null)
                            roots.Add(outer);
                    }
                }
                return roots.Select(go => new InstanceOverrides(go)).ToList();
            }

            bool Matches()
            {
                var current = PrefabUtility.GetPropertyModifications(m_Root) ?? Array.Empty<PropertyModification>();
                return current.Length == m_Original.Length && current.Zip(m_Original, (a, b) =>
                    a.target == b.target && a.propertyPath == b.propertyPath &&
                    a.value == b.value && a.objectReference == b.objectReference).All(equal => equal);
            }

            internal void Restore()
            {
                if (m_Root == null)
                    throw new InvalidOperationException("An affected Prefab instance disappeared.");
                if (Matches())
                    return;
                PrefabUtility.SetPropertyModifications(m_Root, m_Original);
                if (!Matches())
                    throw new InvalidOperationException($"Could not restore overrides on '{m_Root.name}'.");
            }
        }

        void Unload()
        {
            if (m_Contents != null)
                PrefabUtility.UnloadPrefabContents(m_Contents);
            m_Contents = null;
        }

        static void CheckScripts(GameObject root)
        {
            foreach (var item in root.GetComponentsInChildren<Transform>(true))
                if (GameObjectUtility.GetMonoBehavioursWithMissingScriptCount(item.gameObject) != 0)
                    throw new InvalidOperationException($"Missing Script on '{item.name}'.");
        }

        static void RecordOverrides(Component component)
        {
            if (PrefabUtility.IsPartOfPrefabInstance(component))
                PrefabUtility.RecordPrefabInstancePropertyModifications(component);
        }

        void ApplyScene(Component component, SerializedObject data)
        {
            using (var scope = new AuthoringUndoScope("Set serialized fields"))
            {
                var group = Undo.GetCurrentGroup();
                try
                {
                    Undo.RegisterCompleteObjectUndo(component, "Set serialized fields");
                    data.ApplyModifiedPropertiesWithoutUndo();
                    RecordOverrides(component);
                    Verify(component);
                    EditorSceneManager.MarkSceneDirty(component.gameObject.scene);
                }
                catch
                {
                    scope.Cancel();
                    Undo.RevertAllDownToGroup(group);
                    throw;
                }
            }
        }

        object Result(string path, bool changed, bool saved) => new
        {
            target = m_Target, sourcePath = path, dryRun = m_DryRun, changed,
            applied = changed && !m_DryRun, saved, fields = m_Results
        };

        static Object Resolve(string id)
        {
            if (!GlobalObjectId.TryParse(id, out var gid) || gid.targetObjectId == 0)
                throw new ArgumentException("Expected a valid GlobalObjectId from resolve_target.");
            var obj = GlobalObjectId.GlobalObjectIdentifierToObjectSlow(gid);
            if (obj == null || GlobalObjectId.GetGlobalObjectIdSlow(obj).ToString() != id)
                throw new ArgumentException("Stale GlobalObjectId. Resolve the target again.");
            return obj;
        }

        // Map between a saved asset and its isolated contents without name
        // searches. Duplicate siblings and repeated same-type components matter.
        static Object Map(Object value, GameObject from, GameObject to)
        {
            var node = value as GameObject ?? (value as Component)?.gameObject;
            if (node == null || node.transform.root.gameObject != from)
                return value;
            var indices = new Stack<int>();
            for (var t = node.transform; t.parent != null; t = t.parent)
                indices.Push(t.GetSiblingIndex());
            var dest = to.transform;
            foreach (var index in indices)
                dest = dest.GetChild(index);
            if (ObjectResolver.GetHierarchyPath(node) != ObjectResolver.GetHierarchyPath(dest.gameObject))
                throw new InvalidOperationException("Prefab hierarchy changed.");
            if (value is GameObject)
                return dest.gameObject;
            var slot = Array.IndexOf(node.GetComponents<Component>(), value);
            var result = dest.GetComponents<Component>()[slot];
            if (result == null || result.GetType() != value.GetType())
                throw new InvalidOperationException("Prefab component changed.");
            return result;
        }

        bool Stage(SerializedObject data)
        {
            var seen = new HashSet<string>(StringComparer.Ordinal);
            for (int i = 0; i < m_Changes.Count; i++)
            {
                var item = m_Changes[i] as JObject;
                var name = item?["field"]?.Type == JTokenType.String ? (string)item["field"] : null;
                try
                {
                    if (string.IsNullOrWhiteSpace(name) || item.Count != 3 ||
                        item["expected"] == null || item["value"] == null)
                        throw new ArgumentException("Provide exactly field, expected and value.");
                    var prop = data.FindProperty(name);
                    if (prop == null || prop.propertyPath != name || !prop.editable)
                        throw new ArgumentException("Field missing, noncanonical or not editable.");
                    if (!seen.Add(name))
                        throw new ArgumentException("Duplicate field.");
                    switch (name.Split('.')[0])
                    {
                        case "m_Script": case "m_GameObject": case "m_PrefabAsset":
                        case "m_PrefabInstance": case "m_CorrespondingSourceObject":
                        case "m_Father": case "m_Children": case "m_ObjectHideFlags":
                            throw new ArgumentException("Structural fields are not supported.");
                    }

                    var before = Read(prop);
                    var expected = item["expected"];
                    if (prop.propertyType == SerializedPropertyType.ObjectReference && expected is JObject handle)
                        expected = handle["globalId"];
                    if (!Same(before, expected))
                        throw new ArgumentException($"Expected value differs from current value {before.ToString(Newtonsoft.Json.Formatting.None)}.");
                    Set(prop, item["value"]);
                    var after = Read(prop);
                    m_Results.Add(new JObject { ["field"] = name, ["before"] = before, ["after"] = after });
                }
                catch (Exception ex)
                {
                    throw new ArgumentException($"changes[{i}] '{name}': {ex.Message}", ex);
                }
            }
            return m_Results.Any(row => !Same(row["before"], row["after"]));
        }

        static bool Same(JToken a, JToken b)
        {
            if (a.Type == JTokenType.Float && b != null && (b.Type == JTokenType.Integer || b.Type == JTokenType.Float))
                return a.Value<double>() == b.Value<double>();
            return JToken.DeepEquals(a, b);
        }

        JToken Read(SerializedProperty prop)
        {
            switch (prop.propertyType)
            {
                case SerializedPropertyType.ObjectReference:
                    var obj = prop.objectReferenceValue;
                    if (obj == null)
                    {
                        if (prop.objectReferenceInstanceIDValue != 0)
                            throw new ArgumentException("Missing reference.");
                        return JValue.CreateNull();
                    }
                    if (m_Contents != null)
                        obj = Map(obj, m_Contents, m_AssetRoot);
                    var id = GlobalObjectId.GetGlobalObjectIdSlow(obj).ToString();
                    if (Resolve(id) != obj)
                        throw new ArgumentException("Reference is not stable.");
                    return new JValue(id);
                case SerializedPropertyType.Integer:
                case SerializedPropertyType.Float:
                case SerializedPropertyType.Boolean:
                case SerializedPropertyType.String:
                case SerializedPropertyType.Enum:
                    return JToken.FromObject(SerializedPropertyConverter.GetValue(prop));
                default:
                    throw new ArgumentException("Select a scalar leaf, array element or object reference.");
            }
        }

        void Set(SerializedProperty prop, JToken value)
        {
            var type = value.Type;
            switch (prop.propertyType)
            {
                case SerializedPropertyType.ObjectReference:
                    if (value is JObject handle)
                    {
                        if (handle["globalId"]?.Type != JTokenType.String)
                            throw new ArgumentException("A reference object requires a globalId.");
                        value = handle["globalId"];
                    }
                    if (value == null || (value.Type != JTokenType.Null && value.Type != JTokenType.String))
                        throw new ArgumentException("Use a GlobalObjectId or null for a reference.");
                    var obj = value.Type == JTokenType.Null ? null : Resolve((string)value);
                    if (obj != null && !EditorUtility.IsPersistent(obj))
                    {
                        var owner = (Component)prop.serializedObject.targetObject;
                        var go = obj as GameObject ?? (obj as Component)?.gameObject;
                        if (m_Contents != null || go == null || go.scene != owner.gameObject.scene)
                            throw new ArgumentException("Reference belongs to a different scene.");
                    }
                    if (obj != null && m_Contents != null)
                        obj = Map(obj, m_AssetRoot, m_Contents);
                    prop.objectReferenceValue = obj;
                    if (prop.objectReferenceValue != obj)
                        throw new ArgumentException("Incompatible reference.");
                    return;
                case SerializedPropertyType.Integer when type != JTokenType.Integer:
                case SerializedPropertyType.Boolean when type != JTokenType.Boolean:
                case SerializedPropertyType.String when type != JTokenType.String:
                case SerializedPropertyType.Float when type != JTokenType.Integer && type != JTokenType.Float:
                case SerializedPropertyType.Enum when type != JTokenType.Integer && type != JTokenType.String:
                    throw new ArgumentException($"Expected {prop.propertyType}, received {type}.");
            }
            SerializedPropertyConverter.SetValue(prop, value, m_EnumValue);
            if (prop.propertyType == SerializedPropertyType.Integer && prop.longValue != value.Value<long>())
                throw new ArgumentException("Integer is out of range.");
            if (prop.propertyType == SerializedPropertyType.Float &&
                (double.IsNaN(prop.doubleValue) || double.IsInfinity(prop.doubleValue)))
                throw new ArgumentException("Float must be finite.");
        }

        void Verify(Component component)
        {
            using (var data = new SerializedObject(component))
            {
                foreach (var row in m_Results)
                {
                    var name = (string)row["field"];
                    var prop = data.FindProperty(name);
                    if (prop == null || !Same(Read(prop), row["after"]))
                        throw new InvalidOperationException($"Readback mismatch for field '{name}'.");
                }
            }
        }
    }
}
#endif
