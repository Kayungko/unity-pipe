#if UNITY_EDITOR
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Threading;
using System.Threading.Tasks;
using Unity.Pipeline.Commands;
using Unity.Pipeline.Editor.Authoring;
using UnityEditor;
using PackageInfo = UnityEditor.PackageManager.PackageInfo;

namespace Unity.Pipeline.Editor.Commands.Assets
{
    static class UnityPackageImportCommand
    {
        static bool s_Importing;

        [CliCommand("import_asset_package", "Preflight a .unitypackage against this project; import with confirm=true.",
            MainThreadRequired = true, Effect = CommandEffect.Destructive, Tags = new[] { "assets/import" })]
        public static async Task<PipelineCommandResult> Import(
            [CliArg("file", "Absolute path to the local .unitypackage.", Required = true)] string file,
            [CliArg("confirm", "Import after preflight. Default is read-only preflight.")] bool confirm = false,
            [CliArg("timeout_ms", "Budget for the native import completion callback in milliseconds.")] int timeoutMs = 600000)
        {
            if (!Path.IsPathRooted(file) || !string.Equals(Path.GetExtension(file), ".unitypackage", StringComparison.OrdinalIgnoreCase))
                return PipelineCommandResult.Fail("Provide an absolute .unitypackage path", new { stage = "validate" });
            if (timeoutMs <= 0)
                return PipelineCommandResult.Fail("timeout_ms must be positive", new { stage = "validate" });
            if (s_Importing || (confirm && (EditorApplication.isPlayingOrWillChangePlaymode || EditorApplication.isCompiling)))
                return PipelineCommandResult.Fail("Use an idle Editor for package import", new { stage = "preflight", status = "blocked" });

            string staging = null;
            var attempted = false;
            try
            {
                var source = file;
                if (confirm)
                {
                    staging = Path.Combine(Path.GetTempPath(), "upipe-import-" + Guid.NewGuid().ToString("N"));
                    Directory.CreateDirectory(staging);
                    source = Path.Combine(staging, "original.unitypackage");
                    File.Copy(file, source);
                }
                using var input = File.OpenRead(source);
                using var hasher = SHA256.Create();
                var sha256 = BitConverter.ToString(hasher.ComputeHash(input)).Replace("-", "").ToLowerInvariant();
                var entries = UnityPackageArchive.Read(input);
                var plan = Preflight(entries);
                if (plan.Issues.Count != 0)
                    return PipelineCommandResult.Fail("Unity package preflight blocked the import",
                        new { status = "blocked", stage = "preflight", file, sha256, assets = plan.Assets, dependencies = plan.Dependencies, issues = plan.Issues });
                if (!confirm)
                    return PipelineCommandResult.Succeed(new
                    {
                        status = "ready", stage = "preflight", file, sha256, assets = plan.Assets, dependencies = plan.Dependencies
                    });

                var filtered = Path.Combine(staging, "upipe-assets-" + Guid.NewGuid().ToString("N") + ".unitypackage");
                UnityPackageArchive.WriteAssets(input, filtered, plan.Selected);
                s_Importing = true;
                attempted = true;
                var importError = await ImportAndWait(filtered, timeoutMs);
                var unverified = entries.Where(entry => plan.Selected.ContainsKey(entry.Guid) &&
                    (!string.Equals(ExistingGuid(entry.Path), entry.Guid, StringComparison.OrdinalIgnoreCase) ||
                    !string.Equals(AssetDatabase.GUIDToAssetPath(entry.Guid), entry.Path, StringComparison.Ordinal))).Select(entry => entry.Path).ToArray();
                if (importError != null || unverified.Length != 0)
                    return PipelineCommandResult.Fail(importError ?? "Unity did not confirm the imported asset identities",
                        new { status = "import_failed", stage = "import", file, sha256, unverified, mayHaveChanged = true });
                return PipelineCommandResult.Succeed(new
                {
                    status = "imported", stage = "import", file, sha256, assets = plan.Assets, dependencies = plan.Dependencies
                });
            }
            catch (TimeoutException ex) when (attempted)
            {
                return PipelineCommandResult.Fail(ex.Message,
                    new { status = "timed_out", stage = "import", file, mayHaveChanged = true });
            }
            catch (Exception ex)
            {
                return PipelineCommandResult.Fail(ex.Message, new
                {
                    status = attempted ? "import_failed" : "blocked",
                    stage = attempted ? "import" : "preflight", file, mayHaveChanged = attempted
                });
            }
            finally
            {
                if (attempted)
                    s_Importing = false;
                if (staging != null && Directory.Exists(staging))
                    DeleteStaging(staging);
            }
        }

        static async Task<string> ImportAndWait(string archive, int timeoutMs)
        {
            var completed = new TaskCompletionSource<string>(TaskCreationOptions.RunContinuationsAsynchronously);
            var name = Path.GetFileNameWithoutExtension(archive);
            bool Matches(string package) => string.Equals(Path.GetFileNameWithoutExtension(package), name, StringComparison.Ordinal);
            void OnCompleted(string package)
            {
                if (Matches(package))
                    completed.TrySetResult(null);
            }
            void OnFailed(string package, string error)
            {
                if (Matches(package))
                    completed.TrySetResult(error ?? "Unity failed to import the package");
            }
            void OnCancelled(string package) => OnFailed(package, "Unity cancelled the package import");
            using var timer = new CancellationTokenSource();
            var expired = Task.Delay(timeoutMs, timer.Token);
            AssetDatabase.importPackageCompleted += OnCompleted;
            AssetDatabase.importPackageFailed += OnFailed;
            AssetDatabase.importPackageCancelled += OnCancelled;
            try
            {
                // In Unity 2022 this call schedules the actual asset import.
                AssetDatabase.ImportPackage(archive, interactive: false);
                if (await Task.WhenAny(completed.Task, expired) != completed.Task)
                    throw new TimeoutException("Timed out waiting for Unity to complete the package import");
                return await completed.Task;
            }
            finally
            {
                timer.Cancel();
                AssetDatabase.importPackageCompleted -= OnCompleted;
                AssetDatabase.importPackageFailed -= OnFailed;
                AssetDatabase.importPackageCancelled -= OnCancelled;
            }
        }

        sealed class ImportPlan
        {
            public readonly List<object> Issues = new List<object>();
            public readonly List<object> Dependencies = new List<object>();
            public readonly List<object> Assets = new List<object>();
            public readonly Dictionary<string, string> Selected = new Dictionary<string, string>(StringComparer.Ordinal);
        }

        static ImportPlan Preflight(UnityPackageArchive.Entry[] entries)
        {
            var plan = new ImportPlan();
            var paths = new Dictionary<string, UnityPackageArchive.Entry>(StringComparer.OrdinalIgnoreCase);
            foreach (var entry in entries)
            {
                var path = entry.Path;
                var guid = entry.Guid;
                if (!IsProjectPath(path) || !entry.HasMeta || entry.MetaAssetGuid != guid)
                {
                    plan.Issues.Add(new { code = "invalid_asset_entry", path, guid, metaGuid = entry.MetaAssetGuid });
                    continue;
                }
                if (paths.ContainsKey(path))
                {
                    plan.Issues.Add(new { code = "duplicate_package_path", path, guid, otherGuid = paths[path].Guid });
                    continue;
                }
                paths.Add(path, entry);
            }

            foreach (var entry in paths.Values)
            {
                var path = entry.Path;
                var guid = entry.Guid;
                var existingGuid = ExistingGuid(path);
                if (path.StartsWith("Packages/", StringComparison.Ordinal))
                {
                    var package = PackageInfo.FindForAssetPath(path);
                    var available = package != null && string.Equals(existingGuid, guid, StringComparison.OrdinalIgnoreCase);
                    plan.Dependencies.Add(new
                    {
                        path, guid, package = path.Split('/')[1], installedVersion = package?.version, available, existingGuid
                    });
                    if (!available)
                        plan.Issues.Add(new { code = "upm_dependency_unavailable", path, guid, existingGuid });
                    continue;
                }
                if (ProjectPaths.Resolve(path, out _) != path)
                {
                    plan.Issues.Add(new { code = "outside_authoring_root", path, guid });
                    continue;
                }

                var mappedPath = AssetDatabase.GUIDToAssetPath(guid);
                if (!string.IsNullOrEmpty(existingGuid) && !string.Equals(existingGuid, guid, StringComparison.OrdinalIgnoreCase))
                    plan.Issues.Add(new { code = "path_guid_conflict", path, guid, existingGuid });
                if (!string.IsNullOrEmpty(mappedPath) && mappedPath != path)
                    plan.Issues.Add(new { code = "guid_path_conflict", path, guid, existingPath = mappedPath });
                var blocker = FindFilesystemBlocker(entry, paths, existingGuid);
                if (blocker != null)
                    plan.Issues.Add(new { code = "destination_unavailable", path, guid, blocker });
                plan.Assets.Add(new { path, guid, kind = entry.HasAsset ? "asset" : "folder", existingGuid });
                plan.Selected.Add(guid, path);
            }
            if (plan.Selected.Count == 0 && plan.Issues.Count == 0)
                plan.Issues.Add(new { code = "no_project_assets" });
            return plan;
        }

        static string ExistingGuid(string path) =>
            AssetDatabase.AssetPathToGUID(path, AssetPathToGUIDOptions.OnlyExistingAssets);

        static string FindFilesystemBlocker(UnityPackageArchive.Entry entry,
            Dictionary<string, UnityPackageArchive.Entry> paths, string existingGuid)
        {
            var relative = entry.Path;
            var full = Path.Combine(ProjectPaths.ProjectRoot, relative);
            var file = File.Exists(full);
            var directory = Directory.Exists(full);
            if ((file && !entry.HasAsset) || (directory && entry.HasAsset) ||
                (string.IsNullOrEmpty(existingGuid) && (file || directory || File.Exists(full + ".meta") || Directory.Exists(full + ".meta"))))
                return relative;
            // Inspect every ancestor that could redirect Unity's writes or
            // already be occupied by an asset instead of a folder.
            while (true)
            {
                if (IsLink(full) || IsLink(full + ".meta"))
                    return relative;
                var slash = relative.LastIndexOf('/');
                if (slash < 0)
                    return null;
                relative = relative.Substring(0, slash);
                full = Path.Combine(ProjectPaths.ProjectRoot, relative);
                if (File.Exists(full) || (!Directory.Exists(full) && File.Exists(full + ".meta")) ||
                    (paths.TryGetValue(relative, out var ancestor) && ancestor.HasAsset))
                    return relative;
            }
        }

        static bool IsLink(string path)
        {
            try { return (File.GetAttributes(path) & FileAttributes.ReparsePoint) != 0; }
            catch (FileNotFoundException) { return false; }
            catch (DirectoryNotFoundException) { return false; }
        }

        static bool IsProjectPath(string path)
        {
            if (string.IsNullOrEmpty(path) || path.IndexOfAny(new[] { '\\', ':' }) >= 0 ||
                (!path.StartsWith("Assets/", StringComparison.Ordinal) && !path.StartsWith("Packages/", StringComparison.Ordinal)))
                return false;
            var invalid = Path.GetInvalidFileNameChars();
            return path.Split('/').All(segment => segment.Length != 0 &&
                !segment.EndsWith(".", StringComparison.Ordinal) && !segment.EndsWith(" ", StringComparison.Ordinal) &&
                segment.IndexOfAny(invalid) < 0 && !segment.Any(char.IsControl)) &&
                !path.EndsWith(".meta", StringComparison.OrdinalIgnoreCase);
        }

        static void DeleteStaging(string staging)
        {
            // The directory belongs to this request and contains only staged
            // files. Unity owns its extracted assets and native working data.
            foreach (var file in Directory.EnumerateFiles(staging, "*.unitypackage"))
                File.Delete(file);
            Directory.Delete(staging);
        }
    }
}
#endif
