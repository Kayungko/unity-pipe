#if UNITY_EDITOR
using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;
using Newtonsoft.Json.Linq;
using Newtonsoft.Json;
using Unity.Pipeline.Commands;
using UnityEditor;
using UnityEditor.Compilation;
using UnityEngine;
#if UNITY_6000_5_OR_NEWER
using Unity.Scripting.LifecycleManagement;
#endif

namespace Unity.Pipeline.Editor.Commands
{
    /// <summary>
    /// Forces a script recompile that works even when the editor is unfocused or minimized.
    ///
    /// Why this is non-trivial:
    ///  - Unity only runs script compilation while the editor is the active OS application. Pass
    ///    focus=true to bring it to the foreground (editor_focus) before AssetDatabase.Refresh();
    ///    it is off by default because the server keeps the editor ticking while unfocused, so
    ///    compilation still proceeds without stealing the user's foreground window.
    ///  - A successful compile triggers a domain reload, which destroys the managed AppDomain
    ///    (HTTP server, in-flight requests, statics). The triggering request therefore cannot stay
    ///    open and return when done.
    ///
    /// Pattern (mirrors the test runner): completion is reported via a status file that survives the
    /// domain reload. Call "recompile" to trigger, then poll "recompile_status" until status is
    /// "completed" or "up_to_date". A completed compilation may have failed. The client must
    /// tolerate connection errors during the reload.
    /// </summary>
    [InitializeOnLoad]
#if UNITY_6000_5_OR_NEWER
    [NoAutoStaticsCleanup]
#endif
    static class RecompileCommand
    {
        const string StatusFile = "Temp/pipeline_recompile_status.json";

        const string StrictStatusFile = "Temp/pipeline_recompile_strict_status.json";

        static readonly object s_StatusLock = new object();
        static readonly List<string> s_Errors = new List<string>();
        static readonly Regex s_CompilerWarning = new Regex(
            @"^(?:(?<file>.+)\((?<line>\d+)(?:,(?<column>\d+))?\):\s*|(?:CSC\s*:\s*)?)warning\s+(?<code>[A-Z]+\d+):\s*(?<message>.+)$",
            RegexOptions.CultureInvariant);
        static bool s_StrictBatch;
        static string s_StrictRunId;
        static string s_RunId;
        static FileStream s_StrictLog;
        static long s_StrictLogOffset;

        // Focus action, indirected so tests can observe whether focus was performed without
        // actually stealing the OS foreground window.
        internal static Action s_FocusAction = () => FocusEditorCommand.FocusEditor();

        static RecompileCommand()
        {
            CompilationPipeline.compilationStarted += OnCompilationStarted;
            CompilationPipeline.assemblyCompilationFinished += OnAssemblyCompilationFinished;
            CompilationPipeline.compilationFinished += OnCompilationFinished;
        }

        // Launched by upipe compile --strict after Unity imports the project.
        public static void CompileStrictBatch()
        {
            if (!Application.isBatchMode)
                throw new InvalidOperationException("Strict batch compilation requires batch mode.");
            s_StrictBatch = true;
            CompilationPipeline.RequestScriptCompilation(RequestScriptCompilationOptions.CleanBuildCache);
        }

        [CliCommand("recompile", "Force a script recompile (works while unfocused/minimized). Poll recompile_status for completion.", MainThreadRequired = true, Effect = CommandEffect.Stateful, Tags = new[] { "scripts/compile" })]
        public static object Recompile(
            [CliArg("focus", "If true, bring the Editor to the foreground before compiling. Off by default.")] bool focus = false,
            [CliArg("strict", "Recompile all scripts and treat compiler warnings as failures.")] bool strict = false)
        {
            if (s_StrictRunId != null)
                throw new InvalidOperationException("A strict script compilation is already in progress.");
            if (strict && (EditorApplication.isCompiling || EditorApplication.isPlayingOrWillChangePlaymode))
                throw new InvalidOperationException("Strict script compilation requires an idle Editor in Edit Mode.");

            // Unity compiles only while it is the active application. Optionally bring it to the
            // foreground first; off by default (the server keeps the editor ticking while unfocused,
            // so compilation still proceeds).
            if (focus)
                s_FocusAction();

            if (strict)
            {
                s_StrictRunId = Guid.NewGuid().ToString("N");
                var runId = s_StrictRunId;
                try
                {
                    s_StrictLog = new FileStream(Application.consoleLogPath, FileMode.Open, FileAccess.Read,
                        FileShare.ReadWrite | FileShare.Delete);
                    s_StrictLogOffset = s_StrictLog.Seek(0, SeekOrigin.End);
                    WriteStrictStatus("triggered", Array.Empty<string>(), Array.Empty<object>());
                    // Refresh discovers new files and may queue an incremental compilation.
                    // Request the clean build last so Unity keeps the full set of assemblies.
                    AssetDatabase.Refresh();
                    CompilationPipeline.RequestScriptCompilation(RequestScriptCompilationOptions.CleanBuildCache);
                    return new { status = "triggered", runId };
                }
                catch
                {
                    ReleaseStrictRun();
                    throw;
                }
            }

            if (EditorApplication.isCompiling || s_RunId != null)
                throw new InvalidOperationException("Script compilation already in progress. Wait for it to finish.");
            var id = s_RunId = Guid.NewGuid().ToString("N");
            try
            {
                WriteStatus("triggered", false, null);
                return RefreshScripts(id);
            }
            finally
            {
                if (!EditorApplication.isCompiling)
                    s_RunId = null;
            }
        }

        static object RefreshScripts(string id)
        {

            // Trigger asset import + compilation.
            AssetDatabase.Refresh();

            if (EditorApplication.isCompiling)
            {
                // compilationStarted has written "compiling"; a domain reload will follow on success.
                return new { status = "compiling", runId = id, message = "Recompilation started. Poll recompile_status until completed." };
            }

            // An unchanged script can still have errors from the last compile.
            if (EditorUtility.scriptCompilationFailed)
            {
                var errors = s_Errors.ToArray();
                WriteStatus("completed", true, errors);
                return new { status = "completed", runId = id, failed = true, errors };
            }

            // Nothing needed recompilation, and the last compile succeeded.
            WriteStatus("up_to_date", false, null);
            return new { status = "up_to_date", runId = id, message = "No scripts needed recompilation." };
        }

        [CliCommand("recompile_status", "Get the status of the last recompile: idle | triggered | compiling | completed | up_to_date.", MainThreadRequired = false, Effect = CommandEffect.ReadOnly, Tags = new[] { "scripts/compile" })]
        public static string RecompileStatus(
            [CliArg("run_id", "Compilation Run ID returned by recompile.")] string runId = null)
        {
            lock (s_StatusLock)
            {
                if (runId != null)
                {
                    foreach (var file in new[] { StatusFile, StrictStatusFile })
                    {
                        if (!File.Exists(file)) continue;
                        var body = File.ReadAllText(file);
                        if ((string)JObject.Parse(body)["runId"] == runId)
                            return body;
                    }
                    throw new ArgumentException("No retained compilation matches the requested Run ID.");
                }

                if (File.Exists(StatusFile))
                    return File.ReadAllText(StatusFile);
                return "{\"status\":\"idle\"}";
            }
        }

        static void OnCompilationStarted(object _)
        {
            s_Errors.Clear();
            WriteStatus("compiling", false, null);
            if (s_StrictRunId != null)
                WriteStrictStatus("compiling", Array.Empty<string>(), Array.Empty<object>());
        }

        static void OnAssemblyCompilationFinished(string assembly, CompilerMessage[] messages)
        {
            if (messages == null) return;
            foreach (var m in messages)
                if (m.type == CompilerMessageType.Error)
                    s_Errors.Add(m.message);
        }

        static void OnCompilationFinished(object _)
        {
            // Written before the domain reload, so it persists for pollers after the reload.
            var errors = s_Errors.ToArray();
            WriteStatus("completed", errors.Length > 0, errors);
            s_RunId = null;
            if (s_StrictRunId != null)
            {
                try
                {
                    object[] warnings;
                    string diagnosticError = null;
                    try
                    {
                        warnings = ReadStrictWarnings();
                    }
                    catch (IOException ex)
                    {
                        warnings = Array.Empty<object>();
                        diagnosticError = ex.Message;
                    }
                    WriteStrictStatus("completed", errors, warnings, diagnosticError);
                }
                finally
                {
                    ReleaseStrictRun();
                }
            }
            if (s_StrictBatch)
            {
                Debug.Log("[UPIPE] Strict script compilation completed.");
                EditorApplication.Exit(s_Errors.Count > 0 ? 1 : 0);
            }
        }

        static object[] ReadStrictWarnings()
        {
            // Bee can compile an assembly to identical bytes and skip its assembly callback.
            // Read only compiler diagnostics appended to the Editor log by this run.
            if (s_StrictLog.Length < s_StrictLogOffset)
                throw new IOException("The Editor log was truncated during strict compilation.");

            using var reader = new StreamReader(s_StrictLog, Encoding.UTF8, true, 4096, leaveOpen: true);
            var warnings = new List<object>();
            var seen = new HashSet<(string, int, int, string, string)>();
            string text;
            while ((text = reader.ReadLine()) != null)
            {
                var match = s_CompilerWarning.Match(text.Trim());
                if (!match.Success)
                    continue;

                var file = match.Groups["file"].Value.Replace('\\', '/');
                int.TryParse(match.Groups["line"].Value, out var line);
                int.TryParse(match.Groups["column"].Value, out var column);
                var code = match.Groups["code"].Value;
                var message = match.Groups["message"].Value;
                if (seen.Add((file, line, column, code, message)))
                    warnings.Add(new { file, line, column, code, message });
            }
            return warnings.ToArray();
        }

        static void ReleaseStrictRun()
        {
            s_StrictLog?.Dispose();
            s_StrictLog = null;
            s_StrictRunId = null;
        }

        static void WriteStrictStatus(string status, string[] errors, object[] warnings, string diagnosticError = null)
        {
            var failed = errors.Length > 0 || warnings.Length > 0 || diagnosticError != null;
            var payload = new { status, runId = s_StrictRunId, failed, errors, warnings, diagnosticError };
            lock (s_StatusLock)
                File.WriteAllText(StrictStatusFile, JsonConvert.SerializeObject(payload));
        }

        static void WriteStatus(string status, bool failed, string[] errors)
        {
            try
            {
                var payload = new { status, runId = s_RunId, failed, errors = errors ?? Array.Empty<string>() };
                lock (s_StatusLock)
                    File.WriteAllText(StatusFile, JsonConvert.SerializeObject(payload));
            }
            catch (Exception ex)
            {
                Debug.LogError($"[Recompile] Failed to write status file: {ex.Message}");
            }
        }
    }
}
#endif
