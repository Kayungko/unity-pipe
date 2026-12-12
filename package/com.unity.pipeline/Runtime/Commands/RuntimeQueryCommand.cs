using System.Collections.Generic;
using Unity.Pipeline.Commands;
using UnityEngine;
using UnityEngine.SceneManagement;

namespace Unity.Pipeline.Runtime.Commands
{
    static class RuntimeQueryCommand
    {
        [CliCommand("runtime_query", "Read live GameObjects in Play Mode or a development Player. Exact filters combine with AND.",
            MainThreadRequired = true, Effect = CommandEffect.ReadOnly, Tags = new[] { "runtime/hierarchy" })]
        public static PipelineCommandResult Query(
            [CliArg("name", "Exact GameObject name.")] string name = null,
            [CliArg("path", "Exact hierarchy path, e.g. Canvas/Panel/Label. May match multiple nodes.")] string path = null,
            [CliArg("scene", "Scene name or asset path.")] string scene = null,
            [CliArg("instanceId", "Instance ID in this live session. Zero means any.")] int instanceId = 0,
            [CliArg("parentId", "Direct parent's instance ID. Zero means any.")] int parentId = 0,
            [CliArg("component", "Exact simple or full component type name.")] string component = null,
            [CliArg("includeInactive", "Include inactive nodes.")] bool includeInactive = true,
            [CliArg("offset", "Number of matches to skip in instance ID order.")] int offset = 0,
            [CliArg("limit", "Maximum nodes to return (1-200).")] int limit = 50,
            [CliArg("sceneOnly", "Read the active scene without scanning objects.")] bool sceneOnly = false)
        {
            if (!Application.isPlaying)
                return PipelineCommandResult.Fail("Enter Play Mode before querying runtime nodes.");
            if (offset < 0 || limit < 1 || limit > 200)
                return PipelineCommandResult.Fail("Use offset >= 0 and limit between 1 and 200.");

            if (sceneOnly)
            {
                var active = SceneManager.GetActiveScene();
                return PipelineCommandResult.Succeed(new
                {
                    frame = Time.frameCount,
                    activeScene = new { active.name, active.path, active.handle, active.isLoaded }
                });
            }

            // Include persistent runtime roots without creating a probe in DontDestroyOnLoad.
            var inactive = includeInactive ? FindObjectsInactive.Include : FindObjectsInactive.Exclude;
            var nodes = new List<object>(limit);
            var parts = new List<Component>();
            int matched = 0;
            foreach (var go in Object.FindObjectsByType<GameObject>(inactive, FindObjectsSortMode.InstanceID))
            {
                var host = go.scene;
                if (!host.isLoaded || (instanceId != 0 && go.GetInstanceID() != instanceId) ||
                    (scene != null && host.name != scene && host.path != scene) ||
                    (name != null && go.name != name))
                    continue;

                var transform = go.transform;
                var parent = transform.parent;
                int parentInstanceId = parent ? parent.gameObject.GetInstanceID() : 0;
                if (parentId != 0 && parentId != parentInstanceId)
                    continue;
                string hierarchy = path == null ? null : HierarchyPath(transform);
                if (path != null && path != hierarchy)
                    continue;

                if (component != null)
                {
                    go.GetComponents(parts);
                    if (!HasComponent(parts, component))
                        continue;
                }
                if (matched++ < offset || nodes.Count == limit)
                    continue;
                if (component == null)
                    go.GetComponents(parts);
                nodes.Add(new
                {
                    instanceId = go.GetInstanceID(), parentId = parentInstanceId,
                    name = go.name, path = hierarchy ?? HierarchyPath(transform),
                    scene = host.name, scenePath = host.path, sceneHandle = host.handle,
                    siblingIndex = transform.GetSiblingIndex(), childCount = transform.childCount,
                    go.activeSelf, go.activeInHierarchy, components = Describe(parts)
                });
            }
            return PipelineCommandResult.Succeed(new
            {
                frame = Time.frameCount, matched, offset, limit,
                hasMore = matched - offset > nodes.Count, nodes
            });
        }

        internal static string HierarchyPath(Transform node)
        {
            var names = new Stack<string>();
            for (; node; node = node.parent)
                names.Push(node.name);
            return string.Join("/", names);
        }

        static bool HasComponent(List<Component> parts, string name)
        {
            foreach (var part in parts)
            {
                if (!part) continue;
                var type = part.GetType();
                if (type.Name == name || type.FullName == name)
                    return true;
            }
            return false;
        }

        static List<object> Describe(List<Component> parts)
        {
            var result = new List<object>(parts.Count);
            foreach (var part in parts)
            {
                if (!part)
                {
                    result.Add(new { missing = true });
                    continue;
                }
                // Only inspect known display components. Never invoke arbitrary script getters.
                string text = null;
#if PIPELINE_UGUI
                if (part is UnityEngine.UI.Text label)
                    text = label.text;
#endif
#if PIPELINE_TMP
                if (part is TMPro.TMP_Text tmp)
                    text = tmp.text;
#endif
                result.Add(new
                {
                    type = part.GetType().FullName,
                    enabled = part is Behaviour behaviour ? (bool?)behaviour.enabled : null,
                    text,
                    control = RuntimeInteractCommand.State(part)
                });
            }
            return result;
        }
    }
}
