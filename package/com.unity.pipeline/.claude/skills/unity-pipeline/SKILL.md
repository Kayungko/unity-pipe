---
name: unity-pipeline
description: Use upipe to control the Unity Editor or a development Player, edit and verify serialized assets, run tests and builds, capture startup screenshots and visual reports, and inspect asset revisions. Covers live Pipeline commands and local CLI workflows, including headless Windows automation and runtime hot reload. 中文触发：Unity 自动化、改 Prefab、改场景、序列化资产、烘焙、编译测试、构建、截图验收、热重载。Uses the self-maintained Unity Pipeline at github.com/Kayungko/unity-pipe.
---

# Unity Pipeline (agent control)

- **Local CLI workflows** are listed in `upipe schema --json` from CLI v0.2.5. Use `upipe schema watch test --json` for one invocation. Older CLI versions provide `upipe --help` and `upipe <subcommand> --help`. Check `upipe version --json` first.
- **Connected Editor or development Player commands** are discovered with `upipe commands --full --query <name> --project-path <project> --json` or with `--player-path <player-directory>`. Use the returned argument and effect schema to call `upipe exec`. Query by keyword when the name is unknown. Command availability depends on the target package and optional Unity packages.

Use `upipe pkg-status --project-path <project> --json` to check the installed package independently of the CLI version. The Editor normally starts its server automatically (Windows `17800-17849`, elsewhere `7800-7849`). The development Player server uses `7900-7949` by default. Use instance discovery and explicit paths to choose the target. Command-specific guidance is under the package's `Documentation~/commands/`.

For CLI v0.6.0 and Pipeline `0.6.0-2022.45`, use `upipe schema commands --json` then `upipe commands --project-path <project> --effect read_only --group-by tag --json`. For a Player use `--player-path <player-directory>`. Narrow by `--tag` and `--query`, then read `upipe help <name>` on the same target. An empty filtered result does not rule out commands with other effects.

The strongest supported effect is declared per command. `read_only` inspects state. `stateful` can change the session, interact, edit or create output. `destructive` can overwrite, discard, delete or execute arbitrary actions. Treat `unknown` and absent declarations as unclassified. Never infer permission or retry safety from these labels. Exit 30 on an unsupported effect filter means the requested subset was not verified. Discover without the filter and inspect individual declarations.

With CLI v0.6.1 use `upipe help <name> --inputs --json` on the selected target. Inspect `data.parameters` for required flags, defaults, choices and enumInfo. Read `data.inputSchema.properties` for nested fields and array items. Without `--inputs`, schema remains a string. Older packages can omit hints. Never invent missing choices.

Pipeline 0.6.0-2022.56 describes `ObjectRef` alternatives in `anyOf`. For `get_serialized_fields`, use a path or structured target such as `{"target":{"path":"Assets/Card.prefab"},"component":"CanvasGroup","field":"m_Alpha"}`. Supply the component for component fields on a GameObject. For sub-assets, use `guid` with `fileId` and send large IDs as decimal strings to avoid rounding. A bare integer selects a loaded instance. Only use null or an empty handle where the command permits omission.

With UPM `0.6.0-2022.61` in Edit Mode, use `set_serialized_fields` for several scalar leaves or references on one component. Recheck the component GlobalObjectId with `resolve_target` and supply `changes` entries with `field`, `expected` and `value`. Preview first (default). For an authorized edit pass `dry_run=false`. A Prefab requires its containing asset path in `prefab`. Scene instances require a separate explicit save. Never retry a lost write response or use transactional batch for this command. See RECIPES for a PowerShell example.

For visual verification, capture the baseline before editing. A new Editor launched by `upipe open` uses `-nographics`. On a null graphics device stop capture and request a graphics-enabled Editor. Do not fall back to `screenshot` there: packages before `0.6.0-2022.62` can crash the Editor. For evidence outside Assets, omit `capture_game_view.save_path` (relative to the authoring root, normally Assets). For a single enabled game camera, `screenshot --set view=game --set output=Screenshots/before.png` writes relative to the project root. See RECIPES for camera capture and reload checks.

With Pipeline `0.6.0-2022.60`, use `resolve_target` for duplicate nodes or components. Pass `path=/Panel/Twin` and optional `scene=Assets/Menu.unity`, `component` and `field`. For Prefabs use `path=Assets/Panel.prefab:/Panel/Twin`. Compare source, sibling indices, component index and field. Never pick the first match. Recheck the same query with `global_id` set to the chosen candidate's `target`, especially after reload. Require a unique non-null target. Use that ID for field reads or authorized scene edits. Never reuse old instance IDs. See RECIPES for examples.

For large scene or Prefab trees, check `upipe help get_scene_hierarchy` on the target Editor. With UPM `0.6.0-2022.59` or later, start with `--set root=/Canvas/Panel --set depth=1 --set include_components=false`. Expand nodes with `childCount` selectively. For saved Prefabs use `root=Assets/Panel.prefab:/Panel/Button`. Supply either `path` or `root`. On older packages, use `find_gameobjects` for scene targets.

On Pipeline `0.6.0-2022.57` or later, read a GameObject’s own name with `get_serialized_fields` using `field="m_Name"` and no component. To discover saved Prefab children, read `m_Children` on the root Transform, then `m_GameObject` on a child Transform handle. Use the returned GameObject handle to read its name.

For a saved Prefab, `get_serialized_fields` can read the root using the asset path alone. When an edit is authorized, `set_prefab_serialized_field` requires a **string** target including the actual root name even for a root field (`Assets/Card.prefab:Card`). For a child, append its relative path (`Assets/Card.prefab:Card/Badge`). Verify the hierarchy first. After saving, read the field back from the asset. If the write outcome is unknown, check persisted state before considering another write.

Pipeline 0.6.0-2022.46 describes typed enums in `x-unity-enum`. Prefer names or comma-separated Flags. Numeric command arguments use underlying values. For serialized fields, inspect `get_serialized_fields` descriptors first. Numbers select Unity indices unless `enum_mode=value` is explicit. Use the reported separators and convert decimal value strings to JSON integers without rounding.

With CLI v0.6.2, check optional `error.guidance.category` and `action` after branching on the exit code. For `invalid_arguments`, inspect local usage or live `help <name> --inputs`. For `unavailable`, discover commands on the selected target or check package requirements. For `command_rejected`, inspect preconditions. For `command_failed`, inspect diagnostics and read back state. For `outcome_unknown` or `error.data.outcome == "unknown"`, never replay automatically. Check the existing job, build or target state first. A failure after input injection also requires readback. Hints are advisory and never authorize a retry.

CLI v0.8.7 supports URP 14 visual regression on Unity 2022.3.23f1. Use the matching dedicated preview Player and freshly packed assets. Compare Base-only against a Base/Overlay stack, with the target on an Overlay-only layer. Check `preview.result.renderPipeline`, `missingScripts`, before/after colors, full frames and node baselines. Repeat an earlier clip time to detect state leaking between captures.

CLI v0.8.6 supports `link-xml --project-path DIR --output NEW.xml` or `--check existing.xml` with Pipeline 0.6.0-2022.53+. Generate outside Assets and compare exact bytes. Mismatch returns 20 with both SHA256 values. A staged linker assembly set can differ from the live Editor view. This never installs a linker file or changes build settings.

CLI v0.8.5 supports Pipeline 0.6.0-2022.52 `profiler_connect` with `confirm:true` and optional `player_id` from `profiler_targets` (omit for Editor). Stop recording before switching. Use `profiler_sample` with frame, thread, sample_index and one of file or session_id. Inspect selfMs, framePercent, direct children and parentPercent, paging with offset and limit.

For joint discovery use `upipe schema catalog --json` (CLI v0.8.4+). If the options include `inputs` (v0.9.1+), run `upipe catalog --project-path DIR --include-player PLAYER_DIR --inputs --json`. Omit `--include-player PLAYER_DIR` for Editor only. Older versions accept the same request without `--inputs`.

- Read `data.cli.commands[].invocation` and `options` for local commands. For `run -- …`, put the required `run` flags before the separator. Use `data.waitFor` for submitted IDs.
- Check `data.editor.available` and `data.player.available` separately even on exit 0. Each available source has its own `catalog.commands[]`. Select the exact name on that source, check `effect`, then use `parameters` and `inputSchema.properties` as in `help --inputs`. Preserve large integer IDs when reading JSON. Without `--inputs`, the server schema stays in `schema`.
- For an unavailable source read its `error.code`. If input decoding failed (30), inspect the raw catalog and use `help <name> --inputs` for a single entry on that source. Do not switch targets to perform a write. Refresh discovery after a reload or target change.

CLI v0.8.3 supports `workflow run --config flow.json --output-dir NEW --confirm --project-path DIR` or `watch workflow` with the same flags. Example `{"version":1,"steps":[{"op":"compile"},{"op":"test","filter":"Smoke"},{"op":"preview","config":"live.json"},{"op":"build","config":"dev"},{"op":"player-run"},{"op":"sequence","file":"steps.json"}]}`. Paths relative to the manifest. Build uses `.upipe/builds.json`. Each Player step launches its own Windows IL2CPP development Player from the preceding build or explicit `playerExe`. Sequence requires runtime Pipeline enabled. With CLI v0.9.3 on Windows x64, set `"capture":"screen"` on a workflow sequence step for a 640×480 window on a separate desktop. Check `report/report.json` for source=screen. Missing screen capture stops the sequence after the action. Omit capture to keep batch mode with labeled rerender fallback. Resume only the same single run with `--resume` and unchanged config. Never resubmit an unknown step. Check `failedStep`, per-step receipts/results and NUnit.

CLI v0.8.2 supports `watch preview --project-path DIR --config live.json --output-dir NEW --confirm` on Windows with a live Editor. Use preview-batch JSON, replacing each `bundleDir` with `asset` (e.g. `Assets/Canvas.prefab`) and optionally `replacementKind` for sprite or material. Every saved change refreshes, packs into a new round and compares all resolutions using a dedicated compatible Player. Review `round-*/captures/report.json`.

CLI v0.8.1 supports `watch test --assets` to include saved UI, scene and animation files. Choose `--filter NAME` or `--affected --from REV --to REV` (same P4 flags as `test` if applicable). The latter compares snapshots, so uncommitted saves only trigger a run. `--max-rounds N` stops after N rounds and returns the last outcome. Keep reports outside the project.

CLI v0.8.0 supports resuming a saved successful `--json` receipt from `recompile`, `test` or `build` with `--no-wait`. Use `wait operation --from receipt.json` (stdin by default), `wait compile --run-id ID`, `wait test --run-id ID` or `wait build --build-id ID` on the same project. Compile IDs require Pipeline 0.6.0-2022.51+. Expired IDs fail. Cancellation ends observation only. Never repeat a submit on lost acknowledgement.

CLI v0.7.2 supports a Prefab UI capture alongside the full frame. Use `preview --capture-node /Panel/Title` with a dedicated Player rebuilt with Pipeline 0.6.0-2022.50 or later. The path starts below the Prefab root. Inspect `nodeCapture.imagePath` and top-left pixel `nodeCapture.bounds`. For batch captures, use case fields `"captureNode":"/Panel/Title","resolutions":[{"width":640,"height":360},{"width":480,"height":800}]`. Put optional `baseline` and `nodeBaseline` inside each resolution. Inspect both comparisons in each `id-WIDTHxHEIGHT` row. Omit scene replacement flags for Prefab captures.

CLI v0.7.1 can sample one Prefab clip with `preview --clip Stretch --time 0.5` or batch case fields `"clip":"Stretch","time":0.5`. Supply both fields, including explicit zero for the start. Use a dedicated Player rebuilt with Pipeline 0.6.0-2022.49 or later. Choose a unique clip name on an Animator controller or legacy Animation. Omit replacement options. Read `sample.clip`, `sample.time` and `sample.clipLength` in the preview response. Times are seconds. Sampling evaluates the clip directly and does not simulate state transitions or gameplay.

CLI v0.7.0 adds `preview-batch --reuse-player` for a single manifest on Windows x64. Use a dedicated Development Player rebuilt with Pipeline 0.6.0-2022.48 or later and matching bundles. Each case gets its own screenshots. Inspect `session.playerPid`, `session.requests`, `session.playerExitCode` and the shared `session.logFile`. A per-case timeout stops reuse. Check `not_run` rows before continuing. Use default isolation for assets that change global state or require a fresh host.

From CLI v0.9.3, synchronous `recompile` waits for an actual domain reload and main-thread readiness after successful compilation. On errors check the Run ID and outcome before taking further action. Never resubmit an unacknowledged trigger.

## 0. Exit codes (branch on these, never parse stderr)

| code | meaning |
|---|---|
| 0 | success |
| 2 | usage error |
| 10 | no running instance (port file missing) |
| 11 | unreachable after domain-reload retry ladder |
| 12 | auth failure — editor restart refreshes the token |
| 13 | busy/settling/queue-full — retryable |
| 20 | command failed (compile errors, failing tests) — details in `error.data` |
| 21 | timeout |
| 22 | job cancelled before completion (see `upipe job <id>`) |
| 30 | protocol mismatch (package too old/new) |
| 50 | internal error (unexpected — report it) |

With `--json`, stdout is always exactly one envelope:
`{"ok": bool, "error": {code,kind,message,retryable,data}?, "data": ...}`.

## 0.5 Response-value field map & write-gates (field-tested)

Exit code 0 does NOT mean the business operation happened — write commands
gate behind `confirm`/`dry_run` and report refusal in **three different
places**. Success = outer `ok=true` AND (`result.applied==true` or
`result.status != "error"`):

| gate style | commands | refusal looks like |
|---|---|---|
| inner `result.status=="error"` | `build`, `bake_*` | outer ok=true, exit 0 — check result.status! |
| outer `ok=false`, `error.code=20` | `clear_*`, `delete_asset`, `switch_build_target`, `create_prefab`/`create_prefab_variant` (overwrite), `open_scene`/`create_scene` (dirty scenes or overwrite), `remove_scene_from_build` | error.message contains "confirm" |
| inner `result.applied==false` | `set_*_settings` | message contains "Refused" |

Dirty-scene refusal from `open_scene`/`create_scene` (non-additive): the
message lists the dirty scene names — run `save_scene`/`save_all` and
retry, or pass `confirm=true` as the explicit choice to DISCARD unsaved
edits (not recoverable). In batch loops treat the refusal as a normal
branch, not an abort; never blanket-`confirm=true` every write command —
only when the refusal message names overwrite/discard semantics.

Read eval return values from `data.result.result` (the `output` field is
always null); scene-hierarchy nodes live under `result.roots`. Asset search:
prefer `eval` + `AssetDatabase.FindAssets` over `exec search` (full-catalog
queries can block >2min). Full field-tested recipes — eval pitfalls (no
`System.Tuple`, no `\n` escapes), missing-script locator, prefab census
strategy, probe-object lifecycle, MSYS path-mangling workaround — see
[`references/RECIPES.md`](references/RECIPES.md) (bundled with the skill;
source of truth: `docs/RECIPES.md` in the unity-pipe repo).

## 1. Install & verify

CLI v0.2.5 and later can install this skill before Unity is running. Use
`upipe plugin install --codex --skill unity-pipeline --bundled --json` for the
copy shipped with the current CLI. `upipe plugin show --skill unity-pipeline --json`
returns its text, CLI version, and SHA256.

With CLI v0.9.2+, check `upipe schema doctor --json` before use. Run
`upipe doctor --project-path DIR --target-dir SKILLS --source PACKAGE.tgz --json`
offline. SKILLS is the parent of the installed `unity-pipeline` directory.
Inspect `data.checks` on success and `error.data.checks` on exit 20. Match by
`component`. Compare the CLI and archive digests with trusted release hashes.
Without `--source`, the UPM check covers only the embedded package manifest.
The Skill check includes its references. Review changes before reinstalling.
Identical skills retain their files and create no backup.

```powershell
upipe pkg-install --project-path $project --source $archive --dry-run   # review, then drop --dry-run
upipe status                # port file + server health + editor_status (auto-detects project from cwd)
upipe commands              # dynamic command surface of the connected instance
```

`upipe pkg-install` refuses read-only targets. Follow the project's checkout
procedure before changing managed files. upipe never runs p4 itself.

## 2. Autonomous edit loop (Editor)

This is the core agent workflow: keep the editor alive, change code, recompile, test.

```powershell
# 1. Keep the editor ticking even when unfocused/minimized. REQUIRED before headless work —
#    Unity otherwise throttles or stalls update/compile when it isn't the active app.
upipe exec set_autotick --set enable=true

# 2. Edit C# source files on disk normally.

# 3. Recompile and WAIT: upipe recompile polls recompile_status through the
#    domain reload until completed/up_to_date. Compile errors → exit 20 with
#    the error list in error.data.
upipe recompile

# 4. (Optional) List available tests without running them.
upipe exec list_tests --set mode=editor        # mode: all | editor | playmode

# 5. Run tests (filter to keep it fast). Failing tests → exit 20, summary in error.data.
upipe test --mode editor --filter MyFixture.MyTest
```

`upipe test` submits `run_tests --async_tests=true` and polls `test_status`.
For an acceptance run, add `--require-match --nunit <file> --json`. A filter
matching no tests normally completes. With `--require-match` it exits 20 even
if the XML says Passed with total=0. Check the exit code and summary.total.
Use `--mode all` for EditMode then PlayMode under one run ID. After fixing a
failure, use `test --rerun-failed --failed-run-id <id>` on the same project.

For a Player preflight, use `upipe build --project-path <project> --dry-run --target StandaloneWindows64 --scene Assets/Example.unity --output-path Builds/Example.exe --json`.
Supply a real scene. Inspect `data.valid`, `scenes`, `target`, and
`validationErrors` (under `error.data` on validation failure, exit 20).
An empty scene list can pass validation. Verify the intended scenes explicitly.
A dry run never queues a build. For a completed build, check the CLI exit code.
Even a Succeeded report fails if totalErrors is positive or errors is nonempty.
For raw `exec build_status` or `exec recompile_status`, decode `data.result`
once more if it is a JSON string. Match the submitted ID before using a report.

## 2.5 Batchmode, Player evidence, and offline review

| Task | Entry point and evidence |
| --- | --- |
| Follow a running Editor's Console | With CLI v0.4.4, run `upipe logs --follow --tail 0 --level warn --project-path <project> --json`. Capture stderr for newline-delimited `entry` and `gap` events. The final stdout envelope retains the last Console session and cursor on timeout or cancellation. Check the snapshot without `--follow`. |
| Run once without a running Editor | `upipe run --unity <Unity.exe> --project-path <project> --json -- test --filter <name> --nunit <xml>`. Use `exec`, `build`, or `preview-pack` after the separator for those workflows. With CLI v0.4.3, add `--log-file <new-path>` before the separator to stream the Editor log to stderr while retaining the file. Add `--no-tail` for file-only logging. Read the result from the single JSON envelope on stdout. |
| Check C# compilation in a closed project | From CLI v0.2.8, use `upipe compile --unity <Unity.exe> --project-path <project> --json`. Check the structured diagnostics and Editor log. With UPM `0.6.0-2022.34`, `--strict` recompiles all scripts and fails on compiler warnings. For an open Editor use `upipe recompile`. |
| Check compiler warnings in an open Editor | Use `upipe recompile --strict --project-path <project> --json` with CLI v0.4.2 and Pipeline `0.6.0-2022.38` in Edit Mode. Pipeline `0.6.0-2022.58` and later imports new scripts during this check. With older packages, run plain `recompile` first to import new files. The strict command recompiles all scripts and returns exit 20 for errors or warnings. Read warnings in `error.data.warnings` and errors in `error.data.errors`. |
| Keep an Editor available across commands | From CLI v0.2.6, use `upipe open --unity <Unity.exe> --project-path <project> --json`. Read `editorPid` and `reused`, then target the same project for subsequent calls. A new Editor runs with `-batchmode -nographics`. When done with an Editor you launched for the task, close it through `upipe exec editor_quit --project-path <project> --json`. |
| Rerun tests on save | `upipe watch test --unity <Unity.exe> --project-path <project> --filter <name> --output-dir <new-directory> --json`. Inspect per-round JSON, logs, and NUnit when the tests ran. Stop the watcher and its temporary Editor when the task ends. |
| Wait for Editor readiness | With CLI v0.4.5, use `upipe wait ready --project-path <project> --timeout 2m --json` before issuing the next command. For an expected domain reload, pass `--after-code-load <previous-count>` from `status` for the same Editor session. Exit 20 indicates compilation failure, 21 a wait timeout, and 22 cancellation. |
| Wait for a submitted test run | With CLI v0.4.5, use `upipe wait test --run-id <id> --project-path <project> --json`. It shares the result, exit codes and `--detail` / `--nunit` options with `test-status --wait`. |
| Resume reading an async test | From CLI v0.2.7, keep the Run ID returned by `upipe test --no-wait --json`. Use `upipe test-status --run-id <id> --project-path <project> --wait --detail failures --nunit <file> --json`. Inspect `error.data` on test failure. A wait timeout leaves the Editor's test run active, so query the same ID again. |
| Cancel an async test by Run ID | Use `upipe test-cancel --run-id <id> --project-path <project> --json` with CLI v0.2.9 and UPM `0.6.0-2022.35` or later. Acknowledgment exits `0`. Stale or inactive IDs exit `20`. Use `test-status` for the same ID to confirm exit `22` after cancellation or to reconcile an unknown outcome. |
| Wait for a Player build | With Pipeline `0.6.0-2022.39` or later, submit `upipe build --confirm` once. On reconnect or timeout, read `upipe exec build_status --project-path <project> --json` and match the original `buildId`. Never resubmit automatically. Exit 20 can mean a failed report (`completed` / `Failed`) or an interrupted queue (`interrupted`). Inspect `error.data`. |
| Build, launch and capture a later scene | `upipe build-run --unity <Unity.exe> --project-path <project> --config <name> --output-dir <new-directory> --wait-for-scene Assets/Scenes/Main.unity --settle-frames 8 --json`. Use CLI v0.2.4 and UPM `0.6.0-2022.33` for the wait flags. The configuration in `.upipe/builds.json` must target Windows x64 Development. Read `frame.scene`, `frame.sceneReadyFrame`, `frame.frame`, and the saved logs. `--player-timeout` covers launch, wait, capture and exit. |
| Replay an existing Windows IL2CPP Development Player | Use CLI v0.4.6 `upipe player-run --player-exe <Game.exe> --output-dir <new-directory> --wait-for-scene Assets/Scenes/Main.unity --settle-frames 8 --timeout 1m --json`. Pick an output directory outside the build. The Player must already include Pipeline startup capture and readiness support. Inspect `frame.scene`, `frame.sceneReadyFrame`, and `playerLog`. Exit 20 includes missing build files, 21 indicates timeout, and 22 indicates cancellation. |
| Capture the Player in Windows CI | In the Windows Runner template, enable `capture_player` with `build`, or run `run-unity-ci.ps1 -Build -CapturePlayer` from PowerShell. The project must build with IL2CPP. Read `reports/run.json` for the Player stage and archive `reports/player-startup/` with the test and build reports. |
| Review rendered asset changes | Pack the asset with `upipe run --unity <Unity.exe> --project-path <project> -- preview-pack …` and use a compatible dedicated preview Player. `preview --component image --crop-to-node` crops scene replacement images. `preview-batch --config <manifest> --output-dir <new-directory> --html --json` writes an offline report. Set `cropToNode: true` on Image cases. Keep the entire output directory when sharing. Node crop requires UPM `0.6.0-2022.32` or later and a Player rebuilt with it. |
| Review a saved Prefab edit | Capture a baseline from a bundle of the original Prefab. Save the change, reload and verify the Prefab, then pack the updated asset. Put the updated bundle and original PNG in a `preview-batch --html` case. From CLI v0.3.2 the report includes the exact PNG used as the baseline and links to it relatively. |
| Compare Profiler captures | Save each capture's `upipe exec profiler_summary --set session_id=<id> --json` response, then use CLI v0.4.0 `upipe profiler-compare --before <file> --after <file> --json` offline. Use the same budget and comparable frame windows. Deltas are after minus before. Inspect frame numbers and treat a null GC statistic as unavailable data. |
| Compare Profiler hotspots | From CLI v0.4.1 add `--before-markers <file> --after-markers <file>` with saved `profiler_rank_markers` results. Match each report's session and frame range to its summary, and apply the same marker filters on both sides. Read the original `peak` values to pass the frame, thread and sample index back to `profiler_frame_paths`. A single-sided or ambiguous marker row has a null delta. |
| Inspect a revision without Unity open | Discover the local `asset-*` and `repo-check` commands with `--help`. Match the command's documented Git or P4 inputs and use `--json` to read the findings. |

See the [unity-pipe README](https://github.com/Kayungko/unity-pipe#readme) for build configurations and preview manifests. Keep Unity acceptance in a disposable project and preserve evidence outside it before cleaning up its Editor, Player and Hub entries.

### Inspect live nodes

With Pipeline `0.6.0-2022.41` or later discover `commands --full --query runtime_query`. In Play Mode use `upipe exec runtime_query --project-path <project> --params '{"name":"Caption","component":"Text"}' --json`. For a development Player substitute `--player-path <player-directory>`. Exact filters combine. Inactive nodes are included by default. Inspect `data.result.matched`, `nodes` and `hasMore`. Page with `offset` and `limit` (1–200) while the scene is stable.

Zero matches is a successful empty result. For ambiguous paths compare scene, parentId and siblingIndex before selecting an instanceId. Query direct children with parentId. After input, wait for UI processing and read activeSelf, activeInHierarchy and components[].text by instanceId on the same target. Re-discover IDs after reload. Active nodes can still be blocked. Edit Mode and invalid paging return exit 20.

### Run a runtime sequence

With CLI v0.5.4 and Pipeline `0.6.0-2022.43`, check `upipe schema sequence --json` and discover `runtime_query` and `runtime_interact` on the target. Use `upipe sequence --project-path <project> --file steps.json --timeout 30s --json` in Play Mode or substitute `--player-path <player-directory>`. Example file with paths to adapt:

```json
{"version":1,"steps":[
  {"op":"query","path":"Canvas/Submit","as":"button"},
  {"op":"click","ref":"button"},
  {"op":"wait","condition":"present","path":"Canvas/Form","timeout":"3s"},
  {"op":"type","path":"Canvas/Form/Name","text":"Demo"},
  {"op":"assert","condition":"text","path":"Canvas/Form/Name","expected":"Demo"}
]}
```

Use exact unique targets. Query aliases bind only within the run. Interactions also accept `toggle` and `slide` with numeric `normalizedValue`. Use native JSON booleans and numbers for expected states. Assert samples once. Wait polls within the sequence deadline. Never include credentials. On failure read `error.data.failedStep` (1-based), `completed`, and `steps`. An unknown outcome may have changed the app. Do not replay a failed sequence automatically. Inspect live state before deciding what remains.

For CLI v0.9.3, assert a Player screen pixel with `{"op":"assert","condition":"pixel","x":64,"y":250,"expected":"#49E0A8","tolerance":2}`. Use `--player-path` or a workflow sequence with `"capture":"screen"`. Coordinates start at the PNG top left. Compare each RGB channel within tolerance (0–255, default 0). Wait for scene or UI state first. Mismatch stops at that step with exit 20. Read actual, expected and frame in the step result. With reporting, the archived PNG is the frame checked.

### Archive a sequence

With CLI v0.5.5 and Pipeline `0.6.0-2022.44`, add `--report-dir <new-directory>` to a sequence. Check for `console` and either Editor `capture_game_view` or Player `runtime_screenshot`. Allow time for per-step capture. Copy the entire output folder to review `index.html` offline or parse `report.json`. Treat screenshots, inputs and logs as sensitive.

Branch on the original exit code. Inspect `data.report` or `error.data.report` for `status: partial` and warnings. Missing evidence never authorizes a retry. Player images with `source: rerender` reconstruct an empty buffer using one full-screen Built-in camera or, from Pipeline `0.6.0-2022.54`, a single URP Base camera with its Overlay stack. Explicit `allow_rerender: true` permits temporary Canvas bindings and layer changes. Default Player reports allow this fallback except for pixel assertions and strict screen workflows. Multiple active Base cameras or unowned Overlays are rejected. This can invoke rendering callbacks. Only `source: screen` records the displayed frame.

For CLI v0.9.4+, use `upipe report-export --report-dir DIR --output NEW.html --json` for offline review on another machine. Point DIR at the sequence folder with report.json. The single HTML embeds original PNGs. Console logs are omitted unless you pass `--include-logs`. Check screenshots, selectors and results for sensitive data. Compare the delivered HTML SHA256 with `data.sha256`. Check `data.sequenceExitCode` and `failedStep` for the original outcome even when export succeeds. Only images matching a recorded digest count towards `verifiedScreenshots`. Never replay a step to replace missing evidence.

### Wait for a runtime condition

Use CLI v0.5.3 and Pipeline `0.6.0-2022.43`. Discover `upipe schema wait runtime --json` and the target's `runtime_query`. In Play Mode use `upipe wait runtime --project-path <project> --condition text --path Canvas/Result --expected Done --timeout 10s --json`. For a development Player substitute `--player-path <player-directory>`. Node filters include exact `--path`, `--name`, `--instance-id` and optional `--scene`.

Use `present` or `absent` for existence including inactive nodes. For `active`, `interactable`, `is-on`, Slider `value`, `text` or active `scene` choose `--expected` or `--changed`. Scene waits take no node filter. Start a change wait before the action or prefer an explicit expected value afterwards. Short transitions between samples can be missed. Inspect `data.last` or `error.data.last`. Exit 11 means a lost or replaced session, 20 includes ambiguity, 21 timeout, 22 cancellation. Re-check state before acting. Never replay a write to restart a wait.

### Interact with a uGUI node

Discover `runtime_interact` on Pipeline `0.6.0-2022.42` or later. Use `runtime_query` to identify one live GameObject. In Play Mode try `upipe exec runtime_interact --project-path <project> --params '{"path":"Canvas/Submit","action":"click"}' --json` or choose `--player-path <player-directory>`. Use `instanceId` for ambiguous paths. Actions are Button `click`, Toggle `toggle`, Slider `slide` with `normalizedValue` (0–1), and uGUI InputField `type` with replacement `text`. Requires InputSystemUIInputModule and an enabled mouse. Never send credentials.

Check `data.result.before`, `after` and `verified`. Re-query `components[].control` or the expected downstream node after callbacks. Exit 20 with `error.data.injected=false` indicates rejection before input. Inspect `reason` and `blockerId`. With `injected=true`, partial changes may persist. Read back before any further action. Never auto-replay or bypass a blocker.

### Keyboard and pointer input

With Pipeline `0.6.0-2022.40` or later, discover `commands --full --query simulate` on the intended target. In Play Mode use `upipe exec simulate_key --project-path <project> --params '{"key":"Space","action":"press"}' --json`. In a development Player use `upipe exec simulate_pointer --player-path <player-directory> --params '{"x":320,"y":240,"action":"click"}' --json`. Both commands support either target. Use game pixels from the bottom left. Pair explicit `down` with `up`.

Require active Input System (new or Both) and an enabled device. For uGUI check EventSystem and InputSystemUIInputModule. Exit 20 includes Edit Mode, Legacy, missing devices and invalid input. An injected event can miss or hit a blocker. Verify the resulting state after UI processing. Never retry uncertain input automatically or invoke a button callback as proof of a click.

## 3. Runtime hot reload

Check the target's `commands --full` first. In **Edit Mode**, read
`exec get_runtime_pipeline_settings` and record `data.result.values`.
On Unity 2022.3, Editor Play Mode needs `enableInBuilds=true` to register
hot reload methods. With the default settings, compilation can succeed
while the method still runs its old body (`No Methods Applied`).
`autoStart` controls server startup. Editor hot reload also works with it off.

This setting persists and affects later builds. Only change it in a project
where the user permits that change. For an isolated Editor test starting
with the runtime disabled, preview the change, apply it and read it back:

```powershell
upipe --project-path $project --json exec set_runtime_pipeline_settings --params '{"settings":{"enableInBuilds":true,"autoStart":false},"dry_run":true}'
upipe --project-path $project --json exec set_runtime_pipeline_settings --params '{"settings":{"enableInBuilds":true,"autoStart":false},"confirm":true}'
upipe --project-path $project --json exec get_runtime_pipeline_settings
```

Start a fresh Play Mode session with `editor_play`. For a Development
Player, keep the project's intended server startup and connection settings.
After a temporary Editor test, even on failure, stop only a session you
started (`editor_stop`), restore changed settings to their recorded values
in Edit Mode and verify them. Leave existing user sessions running.

### In-place reload of a tagged method

1. Add `[HotReload]` to a public instance method returning void before building.
2. With the compiled baseline running, edit the body only. Keep the signature
   unchanged, including for a method in a second partial declaration.
3. Choose the backend and send the file to the **Editor** with an explicit
   `--project-path`. For Editor Mono use `exec reload_file --set filename=Assets/Spinner.cs`.
   Use `reload_file_editor_interpreter` to check the interpreter subset in Play Mode.
   For an IL2CPP Development Player use `exec reload_file_player_interpreter --set filename=Assets/Spinner.cs --set player=<connected-id>`.
   Verify the Unity PlayerConnection ID for that Player first. Never omit it
   or use -1 for a single target. A PID or Profiler target ID is not a substitute.
4. Inspect `data.result.success` in addition to the exit code. Signature
   rejection can return exit 0 and outer ok=true. Preserve the last working
   body on failure. Restore the original source and reapply to roll back.
   Check live behavior on the target after each change. A push alone does
   not confirm execution. Unchanged methods can return an up-to-date result.

### Alternative: with helper — `reload_file_override`

1. Tag the method `[HotReloadWithOverrides]` and route it via
   `HotReloadHelper.ExecuteWithHotReload(this, "Update", OriginalUpdate)`.
2. In a **separate file that does not redeclare the target type**, add a
   `public static` method tagged `[HotReloadOverrideMethod("BossController.Update")]`
   taking the instance first.
3. Apply: `upipe exec reload_file_override --set filename=Assets/HotReload/BossOverrides.cs`

`upipe exec hotreload_status` shows active overrides.

## 4. Quick C# eval (Runtime)

```powershell
upipe eval "return 2 + 2;"
upipe eval-file Assets/Scratch.cs
upipe eval "return 2 + 2;" --eval-timeout 60000 --job   # long eval: detach, then upipe job <id>
```

## 4.5 Detached jobs (long build/bake/eval)

```powershell
upipe exec <cmd> --job            # or: upipe eval "…" --job
upipe job <id> --timeout 45m      # wait; default 10m
upipe job-cancel <id>             # POST {"id":…}; terminal state is "canceled" → exit 22
upipe progress                    # snapshot of the in-flight command (does not block exec)
```

Jobs do not survive a domain reload. Cancel body field is `id` (not `jobId`).

## 5. Project audit (Editor)

Use `upipe asset-package-inspect --file <file.unitypackage> --json` to list stored paths, GUIDs, metadata presence, and SHA256 without Unity. Use `upipe asset-package-export --asset Assets/Path --output <new.unitypackage> --project-path <project> --json` with a running Editor and UPM `0.6.0-2022.36` or later. Repeat `--asset` for multiple roots. Add `--include-dependencies` when the output should include references, then inspect the actual package for its contents and any `Packages/` entries.

With UPM `0.6.0-2022.37` or later, use `upipe asset-package-import --file <file.unitypackage> --project-path <target-project> --json` for read-only preflight. Review `assets`, `dependencies`, and `error.data.issues` on exit `20`. Add `--confirm` to recheck and import. Install any missing UPM dependency in the target before confirming. After import, verify the serialized references relevant to the user's workflow. Same-path, same-GUID assets follow Unity's normal update behavior.

```powershell
upipe audit                 # triggers audit, polls audit_status until terminal
upipe audit --categories Code,Texture --output Temp/pipeline-audit.csv
```

Terminal statuses: `completed` (csvPath + issueCount), `failed`,
`unavailable` (no Project Auditor / rules — see message), `interrupted`
(a domain reload killed the scan — just re-run). Requires Project Auditor
plus its rules (`upipe exec package_add --set identifier=com.unity.project-auditor-rules --set confirm=true`).

## 6. Fallback when upipe is not installed

The CLI is a thin HTTP client; the protocol is directly reachable:

```powershell
# Read <project>/Library/Pipeline/.unity-pipeline-port → { "port": …, "evalToken": … }
$pf = Get-Content "<project>/Library/Pipeline/.unity-pipeline-port" | ConvertFrom-Json
$h = @{ Authorization = "Bearer $($pf.evalToken)" }
Invoke-RestMethod "http://127.0.0.1:$($pf.port)/api/editor_status" -Headers $h          # GET
Invoke-RestMethod "http://127.0.0.1:$($pf.port)/api/exec" -Method Post -Headers $h `
  -ContentType "application/json" `
  -Body (@{ command = "eval"; parameters = @{ code = "return 2 + 2;" } } | ConvertTo-Json)
```

The port file is rewritten after every domain reload — always re-read it.

## Gotchas

- **set_autotick first.** Without it, recompile and tests can hang while the editor
  is unfocused.
- **Hot reload needs the game running.** Enter Play Mode or run a dev Player first.
- **Discover each target separately.** The Editor hides `RuntimeOnly` commands
  such as `runtime_status` from `commands` and `help`. Direct calls can still resolve
  for compatibility. Use the development Player for those commands and choose
  only commands advertised on the intended target. For example, use
  `editor_status` on the Editor and `runtime_status` on the Player.
- **Domain reloads drop connections.** Exit 11 or 13 alone cannot tell you
  whether a write ran. Check `error.retryable` and any outcome or guidance.
  Never replay an unknown outcome. Read back state or resume the original job.
- **Target a specific project** with `--project-path <root>` when cwd is elsewhere.
- **Any command not wrapped as a subcommand** goes through `upipe exec <name> --set k=v`
  (values are JSON-scalar coerced: "true"→bool, "60"→number).
- **Git Bash mangles leading-slash args.** `--set target=/Name` becomes
  `C:/Program Files/Git/Name` (MSYS path conversion) and the command fails with a
  bogus hierarchy-path error. Prefix the call with `MSYS_NO_PATHCONV=1` (or use
  `//Name`); instanceId targets are immune. PowerShell/cmd unaffected.
