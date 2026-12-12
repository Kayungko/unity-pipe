# Runtime commands

Commands served by the Player / dev-build server. Many require a Development build with the runtime Pipeline enabled — see [Runtime setup](../runtime-setup.md). Commands marked `RuntimeOnly` are only registered in a player build.

### `runtime_screenshot`

Pipeline 0.6.0-2022.44 and later. Read the next composited frame in a development Player, including Screen Space Overlay UI. Requires a rendering device and an active runtime driver. Returns `frame`, `width`, `height`, `source` and `base64` (PNG). Fails if no frame renders within two seconds or the screen exceeds 16 megapixels. In Editor Play Mode use `capture_game_view` with `source=screen` and set both dimensions to zero for the Game view aspect ratio.

Default source is `screen`. If a hidden Player returns an empty buffer, optional `allow_rerender=true` permits a single full-screen Built-in camera render with temporary Overlay Canvas binding. This can run rendering callbacks. Camera and Canvas bindings are restored before the response. Treat `source=rerender` as a reconstruction. Sequence reports enable this option and label the image source.

### `runtime_status`
Get comprehensive runtime application status.

No parameters.

**Returns:** `RuntimeStatusResponse`
**Notes:** `MainThreadRequired = true`, `RuntimeOnly`.

### `quit`
Gracefully quit the Unity application.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `exitCode` | no | `0` | Exit code for the application |

**Returns:** `string`
**Notes:** `MainThreadRequired = true`, `RuntimeOnly`.

### `set_target_framerate`
Set the target frame rate for the application.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `frameRate` | yes | `–` | Target frame rate (-1 for platform default, 0 for unlimited) |

**Returns:** `string`
**Notes:** `MainThreadRequired = true`, `RuntimeOnly`.

### `set_timescale`
Set the time scale for the application.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `scale` | yes | `–` | Time scale multiplier (0.0 to pause, 1.0 for normal speed) |

**Returns:** `string`
**Notes:** `MainThreadRequired = true`, `RuntimeOnly`.

### `runtime_query`

Read a main-thread snapshot of loaded GameObjects in Play Mode or a development Player. Includes additive scenes and persistent roots that Unity exposes through FindObjectsByType. Objects with DontSave flags may be omitted. This command does not inspect UI Toolkit elements.

| Parameter | Default | Meaning |
|-----------|---------|---------|
| `name`, `path` | omitted | Exact name or slash-separated path from a root, without a leading slash. Paths can be ambiguous. |
| `scene` | omitted | Scene name or asset path. |
| `instanceId`, `parentId` | 0 | GameObject ID or direct parent's GameObject ID. Zero disables that filter. Negative IDs are valid. |
| `component` | omitted | Exact simple or full component type name. |
| `includeInactive` | true | Set false to require activeInHierarchy. |
| `offset`, `limit` | 0, 50 | Skip a nonnegative number of matches and return 1–200 at most. |
| `sceneOnly` | false | Return just the frame and activeScene (name, path, handle, isLoaded), skipping node enumeration. |

All filters combine with AND and strings are case-sensitive. The result includes `frame`, total `matched`, `offset`, `limit`, `hasMore` and `nodes` ordered by instance ID. Each call reads a new frame, so changes between pages can move entries. A miss returns an empty list. Edit Mode and invalid paging fail with exit 20.

Nodes include scene name, path and handle, hierarchy path, instance and parent IDs, sibling index, child count, activeSelf, activeInHierarchy and components. Components report full type, Behaviour.enabled where applicable and text from UGUI Text or TMP_Text when installed. Missing scripts are marked `missing`. Activation alone does not establish visibility or hit testing. Re-query after scene transitions and never carry IDs between sessions.

The local CLI command `upipe wait runtime` samples this read-only query on one connected instance. Use `--condition present` or `absent` for existence including inactive nodes. For `active`, `text`, `interactable`, `is-on`, `value` or `scene`, supply `--expected` or `--changed`. Scene waits use the active scene, including scenes without root objects. A missing node does not equal false, zero or empty text.

### `runtime_interact`

Stateful asynchronous command for Play Mode and development Players. Supply an exact unique `path` or the live GameObject `instanceId` returned by `runtime_query`. If both are supplied they must match the same node. Target the control itself. Use an active EventSystem, InputSystemUIInputModule and an enabled, unlocked mouse on the primary display. Assign an enabled camera to Camera canvases.

| Action | Control | Input and verification |
|--------|---------|------------------------|
| `click` | Button | Click the center and observe one onClick notification. Check the intended application effect separately. |
| `toggle` | Toggle | Click the center and verify isOn changed. A ToggleGroup can prevent this. |
| `slide` | Slider | Supply `normalizedValue` from 0 to 1. Click the handle or fill track, dragging for small adjustments within the handle. Verify the value after whole-number rounding. |
| `type` | InputField | Supply replacement `text` (up to 1024 UTF-16 units and the field limit). Click to focus, select all, then send GUI key events through InputField.ProcessEvent. Empty text clears. Field validation and font coverage apply. Password and read-only fields are excluded. |

The command checks the actual raycast and event recipient at the intended point. It does not hunt for uncovered edges or bypass blockers. Supported targets are uGUI controls, excluding TMP_InputField and UI Toolkit. Text entry does not drive OS input, IME or submit.

Success returns `instanceId`, coordinates, frame numbers, `before`, `after`, `injected`, `verified` and the observed Button `clicks`. Query `nodes[].components[].control` for a fresh snapshot. A preflight rejection returns exit 20 with `error.data.injected=false` and a reason such as `blocked` (inspect `blockerId`) or `not_interactable`. If input was sent but verification failed, exit 20 includes `injected=true` and the observed state. Partial changes can persist. Never replay uncertain writes automatically.

### `simulate_key`
Simulate a keyboard key event (Input System). Drives the running app.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `key` | yes | `–` | Input System Key name, e.g. Space, W, Enter, LeftArrow. |
| `action` | no | `press` | down \| up \| press (down+up). |

**Returns:** `InputSimulationResponse`
**Notes:** Stateful, main thread, Play Mode or development Player. Requires an enabled device and active Input System (new or Both). Edit Mode, unavailable input and invalid arguments return exit 20 with details in `error.data`.

### `simulate_pointer`
Simulate a mouse/pointer event at screen coordinates (Input System). For uGUI, use an EventSystem with InputSystemUIInputModule. Success acknowledges injection. Check the target after the EventSystem processes the click.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `x` | yes | `–` | Screen X in pixels (origin bottom-left). |
| `y` | yes | `–` | Screen Y in pixels (origin bottom-left). |
| `action` | no | `click` | move \| down \| up \| click (down+up). |
| `button` | no | `left` | left \| right \| middle. |

**Returns:** `InputSimulationResponse`
**Notes:** Stateful, main thread, Play Mode or development Player. Requires an enabled device and active Input System (new or Both). Edit Mode, unavailable input and invalid arguments return exit 20 with details in `error.data`.

### `log`
Write a message to Unity console.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `message` | yes | `–` | Message to log to console |
| `level` | no | `info` | Log level: info, warning, error |

**Returns:** `string`
**Notes:** `MainThreadRequired = true`, `RuntimeOnly`.

### `console`
Get captured Unity console output (Editor or Player; supports tail, level filtering, and follow via a cursor).

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `tail` | no | `100` | Maximum number of most-recent entries to return |
| `level` | no | `log` | Minimum severity to include: log | warn | error |
| `since` | no | `-1` | Cursor: only return entries newer than this seq. Use the 'cursor' from a previous response to follow. |

**Returns:** `ConsoleLogResponse`
**Notes:** `MainThreadRequired = false`. Available in both the Editor and player builds.

### `eval`
Evaluate C# code dynamically using Roslyn compiler.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `code` | yes | `–` | C# code to evaluate |
| `timeout` | no | `5000` | Timeout in milliseconds |

**Returns:** `EvalResponse`
**Notes:** `MainThreadRequired = true`. Available on both editor and runtime.

### `eval_file`
Evaluate C# code read from a `.cs` file on disk. A convenience alternative to `eval` for code
too long to pass inline — edit the file, then evaluate it. The resolved source is run through the
same evaluation path as `eval`.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `file` | yes | `–` | Path to a `.cs` file to evaluate |
| `timeout` | no | `5000` | Timeout in milliseconds |

The `file` is read on the Unity side (relative paths resolve against the Unity process working
directory) and must end in `.cs`. A missing file, a non-`.cs` extension, or an empty file returns
a `Bad Request`.

**Returns:** `EvalResponse`
**Notes:** `MainThreadRequired = true`. Available on both editor and runtime.

> For anything beyond an ad-hoc one-liner — bulk construction, builder scripts — prefer the
> Editor-side [`run_script`](scripts.md#run_script) command, which compiles a versioned project
> `.cs` file in memory and runs a named entry point instead of carrying code through the protocol.

### `reload_file`
Compile and apply in-place [HotReload] edits from a source file.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `filename` | yes | `–` | Source file containing [HotReload] methods (e.g. Assets/Scripts/Player.cs) |
| `timeout` | no | `30000` | Compilation timeout in milliseconds |
| `assemblyDir` | no | `–` | Directory to save compiled assemblies to disk (optional, default is in-memory only) |
| `pdb` | no | `false` | Emit debug symbols (portable PDB) mapped to the original source so breakpoints bind in your editor. Compiles unoptimized. |

**Returns:** `HotReloadResponse`
**Notes:** `MainThreadRequired = true`. See [Hot reload](../hot-reload.md).

### `reload_file_editor_interpreter`
Compile in-place [HotReload] edits and run them through the IlInterpreter VM in this process instead of `Assembly.Load` (IL2CPP-safe; only a minimal host API + the target type are available).

Same parameters as [`reload_file`](#reload_file).

**Returns:** `HotReloadResponse`
**Notes:** `MainThreadRequired = true`. See [Hot reload](../hot-reload.md).

### `reload_file_override`
Compile and apply hot reload file changes immediately.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `filename` | yes | `–` | Hot reload source file to compile (e.g. PlayerTweaks.cs) |
| `timeout` | no | `30000` | Compilation timeout in milliseconds |
| `assemblyDir` | no | `–` | Directory to save compiled assemblies to disk (optional, default is in-memory only) |

**Returns:** `HotReloadResponse`
**Notes:** `MainThreadRequired = true`. See [Hot reload](../hot-reload.md).

### `hotreload_status`
Show current hot reload registry status and statistics.

No parameters.

**Returns:** `HotReloadResponse`
**Notes:** `MainThreadRequired = true`, `RuntimeOnly`.

### `cleanup_hotreload`
Remove old hot reload DLL versions and clear registry.

| Parameter | Required | Default | Description |
|-----------|----------|---------|-------------|
| `assemblyDir` | yes | `–` | Directory containing assemblies to cleanup |
| `force_domain_reload` | no | `true` | Force Unity domain reload after cleanup |

**Returns:** `HotReloadResponse`
**Notes:** `MainThreadRequired = true`, `RuntimeOnly`.

See [Creating commands](../creating-commands.md) and [Connectivity](../connectivity.md).
