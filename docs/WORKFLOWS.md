# 保存后自动验证

以下例子使用 Windows PowerShell 7，工程路径为 $project，报告根目录为 $reports，两个目录互不包含。先用 `upipe catalog --project-path $project --json` 核对当前 Editor 的命令和参数。要同时查看运行中的开发 Player，加 `--include-player <Player 所在目录>`。检查各端的 `available`，离线时仍可以读取本地 CLI 目录。

### 一次读取三端参数

CLI v0.9.1 起可用 `--inputs` 一次解码 Editor 和开发 Player 的参数。旧版先用 `upipe schema catalog --json` 确认是否提供这个选项。没有运行中的 Player 时省略 `--include-player $playerDir`。

```powershell
$reply = upipe catalog --project-path $project --include-player $playerDir --inputs --json | ConvertFrom-Json -Depth 100
if ($LASTEXITCODE -ne 0) { throw $reply.error.message }
$reply.data.cli.commands | Select-Object invocation, options
foreach ($source in 'editor', 'player') {
    $endpoint = $reply.data.$source
    if (!$endpoint) { continue }
    if (!$endpoint.available) {
        Write-Warning "$source $($endpoint.error.code) $($endpoint.error.message)"
        continue
    }
    $endpoint.catalog.commands | Where-Object name -eq 'runtime_query' |
        Select-Object name, effect, parameters, inputSchema
}
```

同名命令按来源分别读取。`inputSchema` 与目标端 `help <name> --inputs` 的结构一致。默认输出保留原始 `schema`。命令行用法错误返回 2。联合查询成功返回 0，离线或目录异常写入相应来源的 `error`。解码失败时该端返回 30，可去掉 `--inputs` 查看原始目录并单独查询目标命令。其他端的目录仍可用。

## 选择执行方式

| 需要验证的内容 | 入口 | 条件 |
| --- | --- | --- |
| 保存脚本后运行测试 | `watch test --unity <Unity.exe> --filter Smoke` | 关闭这个工程的 Editor，每轮自动启动 batchmode |
| 保存资产后比较画面 | `watch preview --config live.json --confirm` | 运行中的 Editor、同工程专用预览 Player |
| 执行一次清单 | `workflow run --config flow.json --confirm` | 执行 Editor 命令时保持工程打开 |
| 保存后执行清单 | `watch workflow --config flow.json --confirm` | 同上，配置在监听启动时读取 |

四个入口都需指定 `--project-path` 和新的 `--output-dir`。监听默认静默 750ms 后执行，期间多次保存只排一轮。运行中再次保存会在本轮结束后重新扫描。每轮写入独立的 `round-NNN/result.json`。失败后继续监听。可用 `--max-rounds 2` 限定两轮，退出码取末轮结果，同时检查汇总中的 `failed`。取消返回 22。

`watch test` 默认只看脚本和程序集等源码，`--assets` 增加场景、Prefab、材质、纹理、动画和 meta 等。可用 `--affected --from REV --to REV` 替代过滤器，走现有 `test` 的 Git 快照或指定 P4 参数的已提交 CL 选测逻辑。保存触发扫描，未提交文件的内容不会自动成为版本快照。

## 视觉清单 live.json

```json
{
  "playerExe": "Preview/Test.exe",
  "cases": [
    {
      "id": "panel",
      "asset": "Assets/Canvas.prefab",
      "captureNode": "/Frame/Outer/Inner/Fill",
      "resolutions": [
        {"width": 640, "height": 360, "baseline": "refs/wide.png", "nodeBaseline": "refs/fill.png"},
        {"width": 480, "height": 800}
      ]
    },
    {"id": "clip", "asset": "Assets/Tile.prefab", "clip": "Stretch", "time": 0.5},
    {"id": "color", "asset": "Assets/Blue.mat", "replacementKind": "material", "node": "/Tile"}
  ]
}
```

资产路径从工程根开始。Player 和基线路径相对清单文件。每轮刷新资源并重新打包，使用同一个专用预览进程完成所有分辨率，退出后查看 `captures/report.html`。省略基线会只采集画面。人工确认后将参考图另存，避免用新截图覆盖基线。普通游戏开发包与专用预览包用途不同。

URP 14 回归时，用一台 Base 相机渲染目标作为基线，再用 Base + Overlay 堆栈复验，让目标层只对 Overlay 可见。核对替换前后的目标色和两套截图之间的差异。分别检查横竖屏全图和遮罩内节点。对同一动画按 0、1、0 秒采样，首尾应相同，中间应有变化。

## 工作流清单 flow.json

```json
{
  "version": 1,
  "steps": [
    {"op": "compile"},
    {"op": "test", "filter": "Smoke"},
    {"op": "preview", "config": "live.json"},
    {"op": "build", "config": "dev"},
    {"op": "player-run"},
    {"op": "sequence", "file": "steps.json"}
  ]
}
```

`dev` 引用工程 `.upipe/builds.json` 的 Windows Development 配置。后两步各启动一次 IL2CPP 开发包，分别验证启动截图和操作序列。也可以省略构建，在对应步骤填写 `playerExe`。操作序列沿用 `sequence` 的 version 1 格式，要求已开启运行时 Pipeline。

从 v0.9.3 起，若每一步都要验证实际合成画面，在 Windows x64 上将序列步骤写为 `{"op":"sequence","file":"steps.json","playerExe":"Build/Probe.exe","capture":"screen"}`。CLI 在独立的 Windows 桌面启动正常渲染的 640×480 窗口，不切换当前桌面。需要有图形设备并允许创建桌面。每步在 `report/report.json` 记录 PNG、帧号和 `source=screen`。取不到原帧时停止后续步骤，已执行的操作仍计入 `completed`，勿直接重放。省略 `capture` 保留批处理模式，截图可能标为 `rerender`。此选项仅用于工作流新启动的 Player。

在 `steps.json` 中可以通过像素颜色断言确认 UI 变化。以下示例假设按钮启用后，左侧状态条从橙色变为绿色。坐标按实际场景调整。

```json
{
  "version": 1,
  "steps": [
    {"op":"wait","condition":"scene","expected":"Launch","timeout":"10s"},
    {"op":"assert","condition":"pixel","x":64,"y":250,"expected":"#FFA546","tolerance":2},
    {"op":"click","path":"Panel/Begin"},
    {"op":"assert","condition":"pixel","x":64,"y":250,"expected":"#49E0A8","tolerance":2},
    {"op":"type","path":"Panel/Name","text":"ORBIT 93"},
    {"op":"assert","condition":"text","path":"Panel/Name","expected":"ORBIT 93"},
    {"op":"click","path":"Panel/Send"},
    {"op":"wait","condition":"scene","expected":"Receipt","timeout":"10s"},
    {"op":"assert","condition":"text","path":"Panel/Echo","expected":"ORBIT 93"},
    {"op":"assert","condition":"pixel","x":100,"y":231,"expected":"#49E0A8","tolerance":2}
  ]
}
```

`pixel` 仅适用于 `assert`。使用工作流的 `capture:"screen"` 或独立的 `sequence --player-path DIR`。以 PNG **左上角**为 (0, 0)，x 向右，y 向下。按 RGB 三个通道分别比较，忽略 alpha。每个通道允许的最大绝对偏差为 `tolerance`（0 到 255 的整数，默认 0）。只取一次原帧，动画或场景过渡需先等待目标状态。参数格式错误在执行前返回 2，越界或颜色不符返回 20 并停止后续步骤。查看步骤结果中的 `expected`、`actual`、`frame` 和 `matched`。报告归档断言使用的那张 PNG，拒绝重渲染替代。

```powershell
upipe workflow run --config flow.json --project-path $project --output-dir "$reports/run1" --confirm --timeout 15m --json
```

查看 `failedStep` 定位第一个失败步骤。编译、测试和构建分开保存提交回执和最终结果，测试另存 NUnit XML。等待被中断后，用同一条命令追加 `--resume` 跳过已完成步骤，按原 ID 接续。配置改变、回执丢失或执行中的操作序列结果未知时拒绝重放。保留报告目录原样，处理实际失败后另起一次运行。

构建结束后先检查退出码。Unity 2022 偶尔会在 `result=Succeeded` 的报告中同时记录错误。此时只要 `totalErrors` 大于 0 或 `errors` 列表非空，`build` 和两种等待命令都返回 20，原始报告保存在 `error.data`，工作流中对应 `error.data.cause`。仅有警告时可继续。用 `--resume` 重新检查同一份构建回执不会重发构建。

也可把 `recompile`、`test`、`build` 的 `--no-wait --json` 原始回执交给 `wait operation --from receipt.json --project-path $project --json`。超时 21 或取消 22 只结束等待。Editor 覆盖旧状态后需要人工核对，不能将最新任务的结果算在之前的提交上。

### 同一目录中的 Player

Windows Player 会在产物目录写入连接文件。若要操作已运行的实例，用 `upipe --player-path $playerPath --json sequence --file $steps`。工作流的 `sequence` 步骤会自行启动并回收 Player。与 `player-run` 一样，检测到该目录已有活动实例时返回 13。保留原实例及连接文件，等它退出或改用单独的产物目录。不要因为返回 13 就结束用户进程。

若工作流失败，先保留本次 JSON 和步骤报告。对缺少成功回执的序列执行 `--resume` 会返回 30，且可能更新步骤目录中的 `error.json`。先核对现场，再决定是否另起一次运行。

### 离线报告交付与复核

使用 v0.9.4 的本地命令导出单次 `sequence` 归档。输入为含 `report.json` 的目录。可用旧版归档，无需连接 Editor 或启动 Player。以下示例采用工作流第一步生成的报告。

```powershell
$reportDir = Join-Path $reports '001-sequence/report'
$html = Join-Path $reports 'review.html'
upipe report-export --report-dir $reportDir --output $html --json
Get-FileHash -Algorithm SHA256 -LiteralPath $html
```

输出必须是新建的 `.html` 文件，父目录须存在。导出成功退出 0。核对 `data.sha256`、`bytes`、`steps` 和 `screenshots`。原序列的结果见 `sequenceStatus`、`sequenceExitCode` 和 `failedStep`，例如导出像素断言失败的报告仍可成功，原序列退出码为 20。用法错误返回 2。归档无效、PNG 损坏或被替换、写入失败等返回 20。只接受目录内对应步骤的 `step-NNN.png` 常规文件，JSON 上限 16 MiB，PNG 合计上限 64 MiB，单图最多 16777216 像素。

新采集的图片在 `report.json` 记录 `imageSha256`。导出时逐张校验，`verifiedScreenshots` 只计有原始摘要且匹配的图片。旧归档没有原始摘要时，只能检查 PNG 并计算当前摘要。未采集到的步骤保留缺图提示。已记录的图片引用丢失则停止导出。工具不重放步骤，不会用其他画面补图。

分享前检查截图、选择器、结果与错误文本中的敏感内容。Console 默认不包含在单文件内，确认需要后可加 `--include-logs`。保留原始归档供追溯。

接收端只复制 HTML 到另一台机器的空目录，核对文件 SHA256。断网后用浏览器打开，记录系统和浏览器版本、步骤数、原退出码与图片数量。点击失败步骤，检查原因、帧号、截图来源和展开后的 PNG 摘要。点击图片可切换显示高度。对比一份成功报告和一份失败报告，记录超时、取消时缺图提示。单机换目录或换浏览器的结果单独记录。

仓库的 [Offline report handoff](../.github/workflows/report-handoff.yml) 用独立的 Windows 与 Linux 托管 Runner 验证传输。Windows 生成四份合成报告和摘要，Linux 在独立目录用断网 Chrome 检查每一步、PNG 字节、错误定位和实际像素。查看 `offline-browser-evidence` 中的 `verified.json` 与四张截图。公开工作流只使用生成的测试数据。真实项目报告需先审查内容并使用获授权的私有渠道。

### 隐藏开发包的截图

操作序列报告会请求允许重渲染。单独调用时，先用 `runtime_screenshot` 读取原画面。如果隐藏窗口返回全透明空帧，且允许重新渲染场景，可显式开启回退。

```powershell
upipe --player-path $playerPath --json exec runtime_screenshot --params '{"allow_rerender":true}'
```

`$playerPath` 指向开发包所在目录。检查返回的 `data.result.source`。值为 `rerender` 时，截图来自额外渲染，不能证明某一帧曾在屏幕显示。回退支持一台全屏 Built-in 相机，或 URP 14 的一台全屏 Base 及其 Overlay 堆栈。主显示器上的活动 Overlay 必须全部归入该栈。多个 Base、未入栈的 Overlay，或需要隔离 UI 却没有空闲层时，命令失败并退出 20。原画面可读时优先使用原画面。

## Editor Play Mode 方法热更

先在目标工程的 Edit Mode 执行以下只读检查。用 `commands --full` 确认当前包提供 `reload_file`、`reload_file_editor_interpreter` 和运行时设置命令。

```powershell
upipe --project-path $project --json exec get_runtime_pipeline_settings
```

检查 `data.result.values.enableInBuilds`。Unity 2022.3.23f1 配合 Pipeline `0.6.0-2022.55` 时，Play Mode 也依赖这个开关创建运行时驱动并注册热更方法。缺省值为 false。即使 `autoStart=true`，此时也可能出现源文件编译成功、方法仍执行旧逻辑的情况。

仅在允许修改设置的开发工程中启用。下面的示例适用于默认关闭运行时 Pipeline 的隔离工程，保留其他设置。它允许创建驱动，同时关闭运行时服务器自动启动。需要自动连接 Player 的工程请保留原有 `autoStart` 值。先记下原值，再预检和确认，最后回读。

```powershell
upipe --project-path $project --json exec set_runtime_pipeline_settings --params '{"settings":{"enableInBuilds":true,"autoStart":false},"dry_run":true}'
upipe --project-path $project --json exec set_runtime_pipeline_settings --params '{"settings":{"enableInBuilds":true,"autoStart":false},"confirm":true}'
upipe --project-path $project --json exec get_runtime_pipeline_settings
```

用 `editor_play` 进入新的 Play Mode 会话。检查 `editor_status` 中的 `playMode=playing`，此时 `status` 也可以是 `playing`。在已编译的 `[HotReload]` 方法上仅修改方法体。调用 `reload_file` 或 `reload_file_editor_interpreter`，传入工程相对路径 `filename`。同时检查退出码、`data.result.success` 和真实运行值。若外层成功但内层返回 `No Methods Applied`，检查设置、Play Mode 和方法注册。签名变化被拒绝后应保留上一次生效的行为。回滚时恢复原始源码并再次应用。即使 `Items` 为空，也可能已经撤销了旧覆盖，检查 `message` 并回读运行值。

该设置会影响后续构建。若只为本次验证临时启用，退出自己启动的 Play Mode 后，在 Edit Mode 恢复原值并回读。不要自动改动正在使用的工程。
