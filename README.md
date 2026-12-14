<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
  <img src="assets/logo.svg" width="400" alt="upipe · Unity Editor Pipeline">
</picture>

**自维护的 Unity Pipeline 薄客户端 · Unity 2022 适配包分发 · AI Harness 插件包**

[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white)](go.mod)
[![Unity 2022.3](https://img.shields.io/badge/Unity-2022.3-111827?style=for-the-badge&logo=unity&logoColor=white)](package/ADAPTATION-2022.md)
[![Zero dependencies](https://img.shields.io/badge/dependencies-zero-16A34A?style=for-the-badge)](#开发)
[![Agent ready](https://img.shields.io/badge/agent-ready-7C3AED?style=for-the-badge)](#ai-提示词大全日常这样用)

[快速开始](#快速开始) · [AI 提示词大全](#ai-提示词大全日常这样用) · [术语表](#术语小词典) · [架构设计](docs/ARCHITECTURE.md) · [协议参考](docs/PROTOCOL.md) · [更新日志](CHANGELOG.md)

</div>

---

## 这是什么

**装完之后，你只要开着 Unity 工程，把下面这句发给 AI 就行——全程不用碰命令行：**

```text
帮我编译这个工程，跑一遍编辑器测试，把结果告诉我。
```

背后发生的事：你（说人话）→ AI 助手 → upipe.exe → 正在运行的 Unity Editor，AI 负责中间所有命令。

- upipe 是一个命令行小工具：AI 用它指挥 Unity 编译、跑测试、改场景、装包；
- 你不需要学任何命令——那是 AI 的活。只想看一眼命令长什么样的，翻到「手动模式」（快速开始最后一节）；
- 前提只有一条：**Unity Editor 自己打开着**（upipe 不会替你启动 Unity）。

> 📌 本仓库为**私有仓库**：下载安装包前需先获得仓库所有者的 GitHub 访问授权。

## 运行自动化操作序列

CLI v0.5.4 复用 Pipeline `0.6.0-2022.43`。先用 `runtime_query` 确认目标，再将[示例文件](examples/runtime/sequence.json)中的控件路径与预期值换成当前工程的实际值。选择一个目标运行。v0.9.3 新增 [Player 原帧像素断言](docs/WORKFLOWS.md)，可在点击、输入和切换场景后核对画面。

```powershell
upipe sequence --project-path $project --file .\steps.json --timeout 30s --json
upipe sequence --player-path $playerDir --file .\steps.json --timeout 30s --json
```

文件包含 `"version": 1` 和按顺序执行的 `steps` 数组。执行前校验文件和引用。每步可以设置 `timeout`，例如 `"2s"`，全局 `--timeout` 限制整次运行。

| op | 参数与行为 |
| --- | --- |
| `query` | 用 `path`、`name` 或 `instanceId` 精确查找一个节点，可加 `scene` 过滤。用 `as` 命名，后续通过 `ref` 引用本次运行中的实例 ID。 |
| `click`、`toggle`、`slide`、`type` | 通过 `path`、`instanceId` 或 `ref` 调用一次 `runtime_interact`。`slide` 需要数值 `normalizedValue`，`type` 需要字符串 `text`。 |
| `wait`、`assert` | 使用下节的 `condition` 和对应 JSON 类型的 `expected`。`present`、`absent` 不传预期值。`wait` 轮询，`assert` 只检查一次。仅等待允许 `changed: true`，基准取本步骤首次有效观测，检查前一步效果建议用明确目标值。 |

结果保留每一步的 `index`、`op`、`status` 和 `result`。首个失败立即停止，检查 `error.data.failedStep`（从 1 开始）、`completed` 和 `steps`。断连 11、断言失败 20、超时 21、取消 22。已执行的操作不会回滚或自动重发。`outcome: "unknown"` 表示请求可能已执行，应先回读状态。手动重跑文件会从第一步重新执行。输入及查询结果可能出现在 JSON 中，请勿放入凭据。

### 离线查看操作序列

CLI v0.5.5 搭配 Pipeline `0.6.0-2022.44`。用 `--report-dir` 指定尚不存在的目录，父目录必须存在。建议放在工程与构建目录外。

```powershell
upipe sequence --player-path $playerDir --file .\steps.json --report-dir .\run-01 --timeout 60s --json
```

要给另一台电脑查看，使用 v0.9.4 的 `upipe report-export --report-dir .\run-01 --output .\run-01.html --json`。只需传输一个 HTML 文件。PNG 保留原始字节，默认省略 Console。导出成功后仍需查看 `data.sequenceExitCode` 判断原操作结果。详见[离线报告交付与复核](docs/WORKFLOWS.md#离线报告交付与复核)。

也可以改用 `--project-path $project`。复制整个目录后用浏览器打开 `index.html`。页面按步骤展示结果、PNG 和自上次读取以来的 Console 日志（每步最近 200 条，可能含其他脚本的输出），失败时直接跳到失败步骤。程序可读取同目录的 `report.json`。报告可能含屏幕内容、输入文本及日志，分享前请检查。

检查 `data.report` 或 `error.data.report`。其中 `status` 为 `complete` 或 `partial`，表示归档完整性。操作结果仍以原退出码和步骤状态为准。采集计入整体超时，可能影响步骤间隔。取消、断连或操作结果未知时保留前面的证据，标注缺失项，不重发操作。已有报告目录在执行前拒绝（退出码 2）。

截图取自步骤结束后的渲染帧。Editor 需要可重绘的 Game View，Player 需要图形设备。隐藏 Player 的屏幕缓冲为空时，仅对单个全屏 Built-in 相机尝试重绘，临时绑定 Overlay Canvas，结束后恢复，可能触发额外渲染回调。报告用 `source=rerender` 标明重绘图，`report.rerendered` 记录数量。需要原始画面时仅使用 `source=screen`。

## 等待运行时条件

在已进入 Play Mode 的 Editor 或开发 Player 上使用 `upipe wait runtime`，显式指定 `--project-path` 或 `--player-path`。推荐配套 Pipeline `0.6.0-2022.43`。命令按约 150 ms 的间隔只读查询同一实例，匹配后返回 `data.last`，含帧号和观测值。

```powershell
upipe wait runtime --project-path $project --condition present --path "Canvas/Panel" --timeout 10s --json
upipe wait runtime --project-path $project --condition text --instance-id -2358 --changed --timeout 10s --json
upipe wait runtime --player-path $playerDir --condition is-on --name Sound --expected true --timeout 10s --json
upipe wait runtime --player-path $playerDir --condition scene --expected Assets/Scenes/Main.unity --timeout 30s --json
```

- 节点用 `--path`、`--name` 或 `--instance-id` 精确匹配，可用 `--scene` 限定场景。多个条件同时生效。重名时先用 `runtime_query` 查 ID。
- `present` 和 `absent` 检查存在性，包含未激活节点。等隐藏用 `active --expected false`。节点不存在时不会满足布尔、文本或数值条件。
- `text`、`active`、`interactable`、`is-on`、`value`、`scene` 需指定 `--expected` 或 `--changed`。布尔值用 true / false，Slider 使用实际值，容差 0.00001。场景按当前活动场景的名称或资源路径匹配。`--changed` 从第一次有效观测开始比较，场景也比较句柄。两次采样之间的短暂变化可能漏过。
- 初始无实例返回 10，等待中断连或实例更换返回 11，歧义或属性不支持返回 20，超时 21，Ctrl+C 取消 22。错误信封的 `error.data` 包含状态、次数和已有的最后观测。等待结束不会重放交互。

## 按节点操作 UGUI

从 Pipeline `0.6.0-2022.42` 起，可在 Play Mode 或 Windows 开发 Player 调用 `runtime_interact`。先用 `runtime_query` 确认唯一目标。下例中的路径和 ID 需换成当前实例的查询结果。

```powershell
upipe exec runtime_interact --project-path $project --params '{"path":"Canvas/Submit","action":"click"}' --json
upipe exec runtime_interact --project-path $project --params '{"path":"Canvas/Sound","action":"toggle"}' --json
upipe exec runtime_interact --player-path $playerDir --params '{"instanceId":123,"action":"slide","normalizedValue":0.7}' --json
upipe exec runtime_interact --player-path $playerDir --params '{"instanceId":456,"action":"type","text":"Hello52"}' --json
```

需要启用 Input System、鼠标和 InputSystemUIInputModule。命中点被遮挡、控件禁用或路径有歧义时，命令返回退出码 20，`error.data.injected=false`。如果已经发出输入但状态与预期不同，检查 `error.data.after`，避免重复发送。用 `runtime_query` 按实例 ID 复查控件或业务结果。[参数与适用范围](package/com.unity.pipeline/Documentation~/commands/runtime.md#runtime_interact)

## 查询运行时节点

Pipeline `0.6.0-2022.41` 起，Play Mode 和开发 Player 可以只读查询当前场景、附加场景和跨场景保留的 GameObject。

```powershell
upipe commands --project-path $project --full --query runtime_query --json
upipe exec runtime_query --project-path $project --params '{"name":"Caption","component":"Text"}' --json
upipe exec runtime_query --player-path $playerDir --params '{"path":"Overlay/Panel/Caption","includeInactive":false}' --json
```

从 `data.result.nodes` 读取路径、实例 ID、父节点 ID、同级序号、激活状态、组件和 UGUI / TMP 文本。同名同路径会保留多个结果。用同一实例返回的 `instanceId` 复查，用 `parentId` 查直接子节点。零匹配返回空数组，Edit Mode 和非法分页返回退出码 20。详见[参数及限制](package/com.unity.pipeline/Documentation~/commands/runtime.md#runtime_query)。

## 模拟键盘和鼠标输入

Pipeline `0.6.0-2022.40` 起，在 Play Mode 或启用 Pipeline 的开发 Player 中使用 Input System。工程需安装 `com.unity.inputsystem`，启用新输入或 Both，并有可用的对应设备。Legacy 可单独使用 Pipeline，输入模拟会返回退出码 20。

```powershell
upipe commands --project-path $project --query simulate --full --json
upipe exec simulate_key --project-path $project --params '{"key":"Space"}' --json
upipe exec simulate_pointer --player-path $playerDir --params '{"x":320,"y":240,"action":"click"}' --json
```

坐标以游戏画面左下角为原点，单位为像素。UGUI 需要 EventSystem、InputSystemUIInputModule 和可命中的图形。成功表示已注入事件，还要等 UI 更新并检查目标状态。回包丢失时先回读状态，避免重复点击。

## 等待 Editor 和异步测试

`upipe wait ready --project-path <项目> --timeout 2m --json` 等待指定 Editor 可执行主线程命令。可在另一个进程启动 Editor 后使用，编译失败时返回 `20`。已知操作会重载时，从 `status` 记录当前 `codeLoadCount`，再加 `--after-code-load N` 等待同一 Editor 进入新代码域。等待超时和取消分别返回 `21`、`22`。

`upipe wait test --run-id <ID> --project-path <项目> --json` 读取 `test --no-wait` 提交的同一轮测试，沿用 `test-status --wait` 的结果、退出码及 `--detail`、`--nunit` 选项。中止等待后可以用同一个 Run ID 继续查询。

## 常驻 Editor Console

`upipe logs --tail 50 --level warn --project-path <项目> --json` 返回最近的警告和错误。加 `--follow` 持续读取，`--tail 0` 从当前游标开始，只接收后续日志。跟踪模式把实时日志写到 stderr，`--json` 时每行一个事件，stdout 在结束时回传单个 JSON 信封。可解析的 C# 和 Burst 诊断会附带诊断码、源文件和行列。Console 丢失历史或切换 Editor 会话时会回传 `gap` 事件，域重载后优先沿用原会话游标。

`--timeout` 限制跟踪总时长，超时返回 `21`。Ctrl+C 返回 `22`，保留最后读到的游标。

## 无常驻 Editor 的 CI

项目安装 Pipeline 包后，`upipe run` 可启动临时 batchmode Editor，执行一次命令、测试或 Player 构建并退出。

```text
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --timeout 5m --json -- exec my_command --set count=3
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --log-file editor-ci.log --timeout 10m --json -- test --mode all --nunit tests.xml
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --log-file build-ci.log --timeout 15m --json -- build --confirm --target StandaloneWindows64 --output-path Builds/QA.exe
```

使用双横线分隔启动参数与 `exec`、`test` 或 `build` 参数。Editor 使用 `-batchmode -nographics`，项目内运行时依赖由 Unity 正常加载。`--log-file` 必须是新路径，省略时在项目的 `Logs` 目录创建独立日志。显式指定日志文件时，CLI 会把本轮 Editor 日志实时转发到 stderr。加 `--no-tail` 只写文件。省略 `--log-file` 时也只写文件。 `--json` 的 stdout 仍然是一个结果信封。执行失败时，`error.data` 也会给出日志路径和执行阶段，已有测试结果放在 `error.data.result`。

项目可以在 `.upipe/builds.json` 保存供 CI 复用的命名配置。路径相对于 Unity 项目根，配置名称区分大小写。

```json
{
  "version": 1,
  "builds": {
    "windows-qa": {
      "target": "StandaloneWindows64",
      "outputPath": "Builds/QA/Game.exe",
      "scenes": ["Assets/Scenes/QA.unity"],
      "options": ["Development", "DetailedBuildReport"]
    },
    "windows-release": {
      "target": "StandaloneWindows64",
      "outputPath": "Builds/Release/Game.exe",
      "scenes": ["Assets/Scenes/Main.unity"],
      "options": ["CompressWithLz4HC", "StrictMode"]
    }
  }
}
```

```powershell
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --timeout 5m --json -- build --config windows-qa --dry-run
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --timeout 15m --json -- build --config windows-release --confirm
```

每套配置须指定目标、输出路径和至少一个场景，按数组顺序打包。省略 `options` 或传空数组时，使用现有默认值 `DetailedBuildReport`。配置字段只传给本次构建。使用 `--config` 时仍可指定 `--dry-run` 或 `--confirm`。`--target`、`--scene`、`--option`、`--output-path`、`--profile` 和 `--scene-preview-bundle` 与 `--config` 互斥。文件格式或配置名错误返回退出码 `2`，Unity 预检发现无效目标、场景或选项时返回 `20`。常驻 Editor 的 `upipe build` 也接受同一配置。

`--timeout` 覆盖启动与执行。取消或超时后回收本次启动的 Editor，已有 Editor 保持独立。写操作要在命令中显式保存。测试支持 NUnit XML。构建使用 `--dry-run` 预检或 `--confirm` 执行，按构建 ID 等到 BuildReport。已提交的构建被中断时返回最后一次观察到的状态，输出目录可能包含不完整的文件。二进制管道和后台任务可用常驻 Editor 的原有入口。

Windows Runner 可使用 [GitHub Actions 模板](examples/ci/unity-windows.yml) 和 [PowerShell 脚本](scripts/run-unity-ci.ps1) 执行测试、可选 Player 构建和结果留档。见 [Windows Runner CI 用法](docs/CI-WINDOWS.md)。

### AI 命令清单和 Skill

`upipe schema --json` 可在没有 Editor 时读取本地命令的调用形式、参数类型、默认值和实例要求。例如 `upipe schema watch test --json`。连接 Editor 或开发 Player 后，用 `upipe commands --full --json` 读取实例公布的命令。

### 处理命令失败

CLI v0.6.2 在部分失败的 `error` 中增加可选的 `guidance` 对象。先按原退出码和 `retryable` 分支，再读取 `category` 和 `action`。`hint` 用于给人阅读。原始诊断仍在 `error.data`。

| category | action | 建议 |
| --- | --- | --- |
| `invalid_arguments` | `inspect_usage` / `inspect_inputs` | 检查 CLI 选项，或在同一目标用 `help <name> --inputs` 查必填项与可选值 |
| `unavailable` | `discover_commands` / `check_requirements` | 查目标实时目录，核对运行模式、包依赖及设置 |
| `command_rejected` | `check_preconditions` | 查看拒绝原因，例如节点被遮挡，解决后重新读取状态 |
| `command_failed` | `inspect_diagnostics` / `verify_state` | 核对诊断与实际状态，已注入输入时尤其要避免重复操作 |
| `outcome_unknown` | `verify_state` | 禁止自动重发，按原任务 ID 或目标状态核实结果 |

例如，写操作发送后断连仍保留 `error.data.outcome="unknown"` 和 `retryable=false`。相同类别也可能来自等待超时、取消或无法解析的回包，不能仅凭退出码决定重发。旧包缺少原因码时，CLI 不靠错误文案推断具体原因。`job --no-wait` 仍然返回原始状态快照。

### 查看命令输入

从 CLI v0.6.1 起，`upipe help <命令名> --inputs --json` 直接返回 `data.inputSchema` 对象。原有 `help` 和 `commands --full` 继续返回 `schema` 字符串。先读 `data.parameters` 的 `required`、`defaultValue`，再查 `inputSchema.properties` 下的嵌套字段和数组元素。

```powershell
upipe help runtime_interact --inputs --player-path $playerDir --json
upipe help set_serialized_field --inputs --project-path $project --json
```

Pipeline `0.6.0-2022.46` 为声明了选项的字符串提供 `choices`，为枚举提供 `enumInfo` 和对应的 schema 扩展 `x-unity-enum`。成员值用十进制字符串保留精度。旧包缺少的提示不会由 CLI 推测。缺少或无法解析输入 schema 时，`--inputs` 返回退出码 30。

| 输入位置 | 名称和组合 | JSON 整数 |
| --- | --- | --- |
| C# 枚举参数 | 成员名，Flags 可用逗号组合 | 枚举底层值 |
| 序列化字段 | 先用 `get_serialized_fields` 读取 `enumInfo.members`，Flags 可用逗号或竖线组合 | 默认是 Unity 索引，指定 `enum_mode=value` 后是底层值或位掩码 |

### 按命令效果发现能力

从 CLI v0.6.0 和 Pipeline `0.6.0-2022.45` 起，可在目标实例上按 `--effect` 筛选。先按标签浏览，再读具体参数。Editor 和 Player 各自返回当前可见的目录，命令能否运行还取决于模式、依赖与参数。

```powershell
upipe commands --project-path $project --effect read_only --group-by tag --json
upipe commands --player-path $playerDir --effect stateful --tag runtime/input --full --json
upipe help runtime_interact --player-path $playerDir --json
```

| effect | 含义 | 示例 |
| --- | --- | --- |
| `read_only` | 查询状态，可能访问服务或缓存 | `runtime_query`、`build_status` |
| `stateful` | 改变会话、执行交互、可撤销编辑或创建新输出 | `runtime_interact`、`set_selection` |
| `destructive` | 可能覆盖或删除内容、丢弃状态、更改工程设置或执行任意操作 | `delete_asset`、`menu`、`batch`、`eval` |
| `unknown` | 项目或扩展命令未声明效果，需先确认行为 | 未设置 `CliCommand.Effect` 的命令 |

筛选和 `--query`、`--tag` 取交集。按命令支持的最高影响归类，即便某次传入 `dry_run` 也不降级。效果声明不改变权限、确认参数、批处理回滚或重试规则。旧包未确认筛选时返回退出码 30，可去掉 `--effect` 查看原始目录，不能把缺失声明当作只读。

v0.2.5 起，CLI 自带同版本的 Skill。用 `upipe plugin show --skill unity-pipeline --json` 查看内容和 SHA256，用 `upipe plugin install --codex --skill unity-pipeline --bundled --json` 安装到 Codex。可以用 `--target-dir <目录>` 代替客户端选项，将 Skill 装到隔离目录。开发时仍可用 `--from <仓库目录>` 安装工作树里的版本。

### 构建后启动并截图

`build-run` 读取工程的 `.upipe/builds.json`，用临时 Editor 构建，等 Editor 退出后启动该次构建产物。配置使用 `StandaloneWindows64`、`Development` 和 `.exe` 输出路径。

```powershell
upipe build-run --unity "C:\Unity\2022.3.23f1\Editor\Unity.exe" --project-path "D:\Projects\MyGame" --config qa --output-dir "D:\Results\qa-run" --json
```

Windows x64 首版使用 Pipeline `0.6.0-2022.31`。输出目录保存 `editor.log`、`player.log`、启动场景 `MainCamera` 的 `frame.png`（640×480）和 `player-result.json`。这张图覆盖主相机渲染内容。Player 截图后自动退出，JSON 回传场景、帧号及本次构建结果。构建预算使用 `--timeout`，Player 启动、截图和退出使用 `--player-timeout`。

先进入引导场景的工程可加 `--wait-for-scene Assets/Scenes/Main.unity --settle-frames 5`。Player 等目标场景成为活动场景并连续保持指定帧数，再截取主相机画面。只指定 `--settle-frames` 时，从首个已加载的活动场景开始计帧，切换活动场景时重新计数。回传的 `frame.sceneReadyFrame` 记录本次连续计帧的起点。等待使用同一份 `--player-timeout` 预算，耗尽时保留日志并返回 `21`。这些选项需要 Pipeline `0.6.0-2022.33`。

### 复跑已有 Windows IL2CPP 开发包

`player-run` 接受已有的 Windows x64 IL2CPP Development Player，需要构建中已包含 Pipeline 的启动截图功能。选用 `--wait-for-scene` 或 `--settle-frames` 时，构建需包含 Pipeline `0.6.0-2022.33` 或更高版。

```powershell
upipe player-run --player-exe "D:/Builds/QA/Game.exe" --output-dir "D:/Results/qa-replay" --wait-for-scene "Assets/Scenes/Main.unity" --settle-frames 8 --timeout 1m --json
```

每次复跑给一个构建目录之外的新输出目录，留档 `player.log`、`frame.png` 和 `player-result.json`。这里的 `--timeout` 覆盖 Player 启动、等待、截图和退出，无需启动 Editor。缺少 exe、IL2CPP 运行库或数据时返回 `20`，超时与取消分别返回 `21` 和 `22`。可从单个 JSON 信封读取阶段、PID 和已生成的日志路径。

### 在关闭 Editor 的工程中编译检查

```powershell
upipe compile --unity "D:/Unity/2022.3.23f1/Editor/Unity.exe" --project-path "D:/Projects/MyGame" --strict --json
```

`compile` 使用临时 batchmode Editor 导入并编译 C#，完成后退出。JSON 包含编译诊断、文件、行列、诊断码以及本次 Editor 日志路径。编译错误返回 `20`。`--strict` 使用 Pipeline `0.6.0-2022.34` 请求全量脚本编译，编译警告也返回 `20`。已有 Editor 时请用 `upipe recompile`。

### 从另一次 CLI 调用接续测试

```powershell
$job = upipe test --project-path "D:/Projects/MyGame" --mode all --filter Smoke --no-wait --json | ConvertFrom-Json
if (-not $job.ok) { throw $job.error.message }
upipe test-status --project-path "D:/Projects/MyGame" --run-id $job.data.result.runId --wait --detail failures --nunit "D:/Results/smoke.xml" --json
```

`test-status` 默认读一次状态，`--wait` 等当前 Run ID 完成。测试失败返回 `20`，取消返回 `22`，等待超时返回 `21`，Unity 内的测试可继续运行。失败详情在 `error.data`，已完成的测试可用 `--nunit` 导出完整报告。按需加 `--require-match` 把零匹配作为失败。Editor 仅保留当前或最近一次报告，新一轮开始后旧 Run ID 会被拒绝。

用 `upipe test-cancel --project-path "D:/Projects/MyGame" --run-id $job.data.result.runId --json` 请求取消该轮测试，需要 Pipeline `0.6.0-2022.35` 或以上。确认回执返回 `0`，接着用 `test-status` 读取该轮的取消状态和退出码 `22`。过期 ID 或没有活跃测试时返回 `20`，详情见 `error.data`。如果回执丢失，用原 ID 查询状态。

### 检查和导出 Unity 资产包

```powershell
upipe asset-package-export --project-path "D:/Projects/MyGame" --asset Assets/UI/Card.prefab --include-dependencies --output "D:/Results/Card.unitypackage" --json
upipe asset-package-inspect --file "D:/Results/Card.unitypackage" --json
```

导出使用运行中的 Editor 和 Pipeline `0.6.0-2022.36`。可重复传入 `--asset`，文件夹按递归导出。使用 `--include-dependencies` 时，由 Unity 决定打包的依赖，结果可能包含 `Packages/` 条目。输出文件须是新文件，父目录须已存在。离线检查列出包内路径、GUID、文件或文件夹、内容字节数、元数据状态，以及包大小和 SHA256，可在关闭 Editor 后运行。

```powershell
upipe asset-package-import --project-path "D:/Projects/Target" --file "D:/Results/Card.unitypackage" --json
upipe asset-package-import --project-path "D:/Projects/Target" --file "D:/Results/Card.unitypackage" --confirm --json
```

导入需要 Pipeline `0.6.0-2022.37`。默认仅读目标工程，回传包 SHA256、资产与 UPM 依赖。遇到同路径不同 GUID、同 GUID 不同路径或包内列出的 UPM 资产无法在目标工程匹配时，返回 `20`，原因见 `error.data.issues`。`--confirm` 在导入前再次预检，交给 Unity 的内容仅含 `Assets/` 条目。UPM 依赖须已安装，结果会记录匹配的版本。导入完成后回读目标路径和 GUID。同路径且同 GUID 的资产按 Unity 原生行为更新。

### 启动常驻 Editor

```powershell
upipe open --unity "D:/Unity/2022.3.23f1/Editor/Unity.exe" --project-path "D:/Projects/MyGame" --timeout 4m --json
upipe commands --project-path "D:/Projects/MyGame" --full --json
upipe exec editor_quit --project-path "D:/Projects/MyGame" --json
```

`open` 等 Pipeline 就绪后返回 `editorPid` 和 `reused`。已有实例可以直接用 `open --project-path <工程路径>` 复用。新启动的 Editor 使用 `-batchmode -nographics` 在后台运行，适用于编译、测试和资产操作。可用 `--log-file` 指定新启动时的日志，也可使用默认日志路径。需要 Game View 画面时使用已有的图形 Editor。

### 保存后自动跑测试

在已安装 Pipeline 适配包、当前没有打开 Editor 的工程里，运行监听命令：

```powershell
upipe watch test --unity "C:\Unity\2022.3.23f1\Editor\Unity.exe" --project-path "D:\Projects\MyGame" --filter MyTests --output-dir "D:\Results\watch" --json
```

- 监听 `Assets` 和嵌入式 `Packages` 中的 `.cs`、`.asmdef`、`.asmref`、`.rsp`，以及包的 `manifest.json`、`package.json`。启动时先记录基线，从第一次保存开始跑测试。
- `--debounce` 默认 `750ms`，连续保存合并为一轮。每轮用独立的 batchmode Editor 导入、编译并按名称过滤器执行测试。`--mode` 默认 `editor`，也支持 `playmode` 和 `all`。一次实际运行使用一份 `--timeout` 预算。
- `--output-dir` 使用尚未创建的目录。子目录 `round-001`、`round-002` 各自保存 `result.json` 和 `editor.log`。测试完成时同时写入 `nunit.xml`。编译或测试失败会记录本轮退出码，并等待下一次保存。
- 进度写入 stderr。`--json` 在命令退出时输出一个信封。Ctrl+C 返回 `22`，收回本次启动的 Editor。

### 本地 Scene Preview

在 Windows x64 上可为使用 Built-in Render Pipeline 的 Unity 工程预览带有 3D Renderer 或 Canvas 的 Prefab。先准备一个空场景作为预览宿主，再按顺序运行以下命令。

```powershell
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --json -- preview-pack --asset Assets/Props/Crate.prefab --output-dir "D:/CI/preview-content" --confirm
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --json -- build --target StandaloneWindows64 --option Development --scene Assets/PreviewHost.unity --scene-preview-bundle "D:/CI/preview-content" --output-path "D:/CI/PreviewPlayer/Preview.exe" --confirm
upipe preview --player-exe "D:/CI/PreviewPlayer/Preview.exe" --bundle-dir "D:/CI/preview-content" --output-path "D:/CI/Crate.png" --json
```

打包目录和 PNG 路径必须是新路径，打包目录须位于项目外。预览 Player 使用 AssetBundle 构建清单保留所需类型，预览时会检查项目、目标平台和 Unity 版本。可以用同一个 Player 渲染兼容的包，引入新脚本类型后应重新构建。加载会运行 Prefab 上的组件，只预览可信项目自己生成的包。进程退出和日志路径由 CLI 回传，`--timeout` 控制预览时限。

屏幕空间 Canvas 统一由预览相机渲染，Overlay 和 Camera 模式都可用。只有 World Space Canvas 的 Prefab 按首个有效根画布的朝向取景，范围包含所有有效根画布。带 3D Renderer 的 Prefab 仍按模型范围取景。PNG 默认 `768×768`，可用 `--width 720 --height 1280` 指定尺寸，宽高各支持 64 至 4096 像素。请用当前 UPM 包构建专用 Player，构建会关闭 Runtime Pipeline 服务。

### 场景内 Sprite 和 Material 替换预览

用实际要预览的 Built-in 场景构建专用 Player。场景需有唯一启用的 `MainCamera` 或仅一台启用的相机。CLI 按完整层级路径定位目标，同级重名导致歧义时会报错。

```powershell
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --json -- preview-pack --asset Assets/Materials/Green.mat --replacement-kind material --output-dir "D:/CI/green-content" --confirm
upipe run --unity "D:/Unity/Editor/Unity.exe" --project-path "D:/CI/Project" --json -- build --target StandaloneWindows64 --option Development --scene Assets/PreviewHost.unity --scene-preview-bundle "D:/CI/green-content" --output-path "D:/CI/PreviewPlayer/Preview.exe" --confirm
upipe preview --player-exe "D:/CI/PreviewPlayer/Preview.exe" --bundle-dir "D:/CI/green-content" --node "/Stage/Target" --material-slot 0 --before-path "D:/CI/Target-before.png" --output-path "D:/CI/Target-after.png" --json
```

材质槽从 0 开始。替换 Sprite 时用 `--replacement-kind sprite` 打包只含一个 Sprite 的资源，并指定带 `SpriteRenderer` 的节点。前后画面在同一帧由同一台场景相机分别渲染，替换只发生在专用 Player 内存中。回传包含场景、节点、组件、前后资源名、帧号、两张 PNG 和 Player 日志路径。

要预览 UGUI `Image`，在有 UGUI 的工程用当前 UPM 包构建专用 Player，打包 Sprite 或 Material，再加 `--component image`。Material 替换的是 Image 的材质属性，省略 `--material-slot`。

```powershell
upipe preview --player-exe "D:/CI/PreviewPlayer/Preview.exe" --bundle-dir "D:/CI/green-content" --node "/Canvas/Panel/Thumbnail" --component image --before-path "D:/CI/Thumbnail-before.png" --output-path "D:/CI/Thumbnail-after.png" --json
```

Camera Canvas 使用其配置的场景相机。预览会临时把该显示器上的 Overlay Canvas 绑定到捕获相机，让前后截图使用同一套布局和遮罩，随后恢复 Canvas 设置。使用支持 UGUI 遮罩的材质时，九宫格、Stencil Mask 和 RectMask2D 由 UGUI 绘制。

### URP 14 场景替换

URP 14 工程可沿用 SpriteRenderer、Renderer 材质槽和 `--component image` 的场景替换命令。Overlay Canvas 使用唯一启用的 Base 相机，或 `MainCamera` 标签选定的 Base 相机。Camera Canvas 绑定 Overlay 相机时，其相机必须属于唯一启用的 Base 堆栈。截图渲染完整堆栈并回传 `renderPipeline` 和 Base `camera`。离屏截图期间 Overlay Canvas 临时绑定到堆栈末端的相机。

URP 14 也支持独立 Prefab 预览，包括 3D 网格、Screen Space Overlay、Screen Space Camera 和 World Space Canvas。使用相同的 Prefab 打包与预览入口。URP Player 通过专用 Base 相机和空闲层捕获，结果回传 `renderPipeline` 和 `camera`。

### 批量截图与视觉回归

UGUI Image 替换可用 `preview --component image --crop-to-node` 输出节点局部图。批量配置在对应 case 中加 `"cropToNode": true`。替换前后使用同一个屏幕矩形，图中保留实际渲染的遮罩和背景。JSON 的 `preview.crop` 记录全图左上角坐标及裁切尺寸。裁切需要用 UPM `0.6.0-2022.32` 重建的预览 Player。

给 `preview-batch` 加 `--html` 会输出 `report.html`。报告包含基线副本、预览截图、差异图和 Player 日志。HTML 使用相对路径，把整个输出目录一起移动或解压，即可离线查看。基线副本就是本次实际比较的图，JSON 的 `comparisons[].baselineImagePath` 指向副本，`baseline` 仍记录输入路径。

要审阅导入后保存的 Prefab 变更，先为原 Prefab 打包并用预览 Player 截图作基线。保存修改并重载验证后，再打一次包。用新包和原截图配置 `preview-batch --html`，即可同时保留修改前后画面和差异。

指定一个已构建的 Windows 预览 Player，以及一组用该 Player 捕获的 Prefab 或场景替换。相对路径按配置文件所在目录解析。默认每项使用独立进程、截图和 Player 日志。

```json
{
  "playerExe": "Builds/Preview.exe",
  "cases": [
    {
      "id": "mesh",
      "bundleDir": "Bundles/Mesh",
      "width": 720,
      "height": 480,
      "baseline": "Baselines/mesh.png"
    },
    {
      "id": "image-replacement",
      "bundleDir": "Bundles/NewImage",
      "node": "/Canvas/Target",
      "component": "image",
      "width": 720,
      "height": 480,
      "beforeBaseline": "Baselines/image-before.png",
      "baseline": "Baselines/image-after.png",
      "channelTolerance": 2,
      "maxChangedPixels": 12
    }
  ]
}
```

```powershell
upipe preview-batch --config visual-check.json --output-dir artifacts/visual-run --json
```

`--output-dir` 须是现有父目录下的新目录。`width` 和 `height` 默认 768。Prefab 截图可省略 `baseline`，仅捕获。场景替换还支持 `beforeBaseline` 和 Renderer 的 `materialSlot`。基准图保持原样。

比较使用解码后的 8 位 RGBA 像素。任一通道差值严格大于 `channelTolerance` 才计为变化像素，默认容差和变化像素上限都是 0。两个基准都存在时分别应用阈值。差异图用洋红标出变化像素，尺寸不一致时报告 `size_mismatch`。

默认单项失败后继续执行。每项记录其退出码，`--timeout` 按单项捕获计时。任一项失败或超出差异阈值时批次返回 `20`，取消返回 `22`，无失败返回 `0`。完整汇总写入 `report.json`，也可从 `--json` 的 `data` 或 `error.data` 读取。

#### 按分辨率对照 UI 全图和节点

CLI v0.7.2 支持在同一帧保留 Prefab 全图和节点截图。请用 Pipeline `0.6.0-2022.50` 或更新版本重新构建专用预览 Player。单次命令会在 `screen.png` 旁写入 `screen.node.png`，两个文件都需要使用新路径。

```powershell
upipe preview --player-exe Builds/Preview.exe --bundle-dir bundles/Menu --width 640 --height 360 --capture-node /Panel/Title --output-path artifacts/screen.png --json
upipe preview-batch --config ui-check.json --output-dir artifacts/ui-01 --reuse-player --html --json
```

在 `ui-check.json` 里按分辨率指定基线。首次采集可以省略两类基线，确认截图后再把它们用于后续对照。

```json
{
  "playerExe": "Builds/Preview.exe",
  "cases": [{
    "id": "menu",
    "bundleDir": "bundles/Menu",
    "captureNode": "/Panel/Title",
    "resolutions": [
      {"width":640,"height":360,"baseline":"baselines/wide.png","nodeBaseline":"baselines/wide.node.png"},
      {"width":480,"height":800,"baseline":"baselines/tall.png","nodeBaseline":"baselines/tall.node.png"}
    ]
  }]
}
```

- 路径从 Prefab 根的子节点开始。目标须为 Canvas 下激活的 RectTransform。截图保留遮罩、遮挡和背景，按投影外接矩形裁到画面内。读 `nodeCapture.bounds` 获取相对全图左上角的像素坐标和尺寸。
- `resolutions` 按清单顺序生成 `menu-640x360` 等独立用例。宽高范围均为 64–4096，展开后的 ID 需唯一且不超过 64 字符。使用数组时，宽高与基线均放在每个分辨率内。原有单尺寸写法仍然有效。
- 报告按 `comparisons[].image` 区分 `preview` 和 `node`，分别应用同一用例的容差。节点仅在对应基线存在时参与比较。场景替换请继续使用 `--node`，不能与 `--capture-node` 合用。
- 屏幕空间 Canvas 在临时副本中绑定预览相机。目标尺寸控制渲染纹理和 Canvas 布局，读取宿主窗口 `Screen.width` 的业务脚本、刘海安全区和真机 DPI 仍需单独验证。

#### 按秒采样 Prefab 动画

CLI v0.7.1 支持在专用预览 Player 上直接采样 AnimationClip。用 Pipeline `0.6.0-2022.49` 或更新版本重建 Player，按 Prefab 的原有打包流程带上 Animator Controller 或旧版 Animation 引用的动画。

```powershell
upipe preview --player-exe Builds/Preview.exe --bundle-dir bundles/Tile --clip Stretch --time 0.5 --output-path artifacts/middle.png --json
```

批次清单也能配合 `--reuse-player --html` 对照多个时点。下面的路径相对于清单文件。

```json
{
  "playerExe": "Builds/Preview.exe",
  "cases": [
    {"id":"start","bundleDir":"bundles/Tile","clip":"Stretch","time":0},
    {"id":"middle","bundleDir":"bundles/Tile","clip":"Stretch","time":0.5,"baseline":"baselines/middle.png"},
    {"id":"end","bundleDir":"bundles/Tile","clip":"Stretch","time":1}
  ]
}
```

片段名区分大小写，使用资源名。请同时提供片段名和秒数，范围为 0 到片段时长，含两端。采样仅用于 Prefab，不能与场景节点替换组合。成功后可读 `sample.clip`、`sample.time` 和 `sample.clipLength`，批次中位于 `cases[].preview.sample`。缺失片段、多个目标匹配同名片段或时间越界会在 `sample` 阶段失败，资源清理成功后继续下一项。

采样在临时副本上直接计算单个片段的姿势。不会重放状态机过渡、混合或游戏逻辑。网格仍按当前姿势自动取景，逐帧对比时请考虑镜头取景的变化。

#### 在一个批次内复用预览 Player

CLI v0.7.0 支持 `--reuse-player`。请用 Pipeline `0.6.0-2022.48` 或更新版本重新构建专用 Windows x64 Development Player。旧 Player 在启动前会收到重建提示。

```powershell
upipe preview-batch --config visual-check.json --output-dir artifacts/session-01 --reuse-player --html --json
```

例如把同一个 Prefab 修改前、修改后、修改前的三个包目录依次填入 `cases[].bundleDir`，每项使用不同的 `id`。首项启动 Player，各项串行加载并释放预览场景及资源包，批次结束后退出。各项仍独立保存图片，`session` 记录共享日志、PID、请求数和进程退出码，`cases[].preview.sessionRequest` 从 1 开始。

缺少依赖等单项错误在资源清理成功后可继续。超时项返回 `21`，批次返回 `20`。超时、取消、进程失联或资源清理失败会结束会话，剩余项标为 `not_run`，不会自动重发。首项超时预算包含进程启动。进程内的静态变量、常驻对象和宿主动画时间会延续，需要完全隔离的用例请保留默认模式。

## 快速开始

从 v0.9.2 起可用 `upipe doctor` 离线核对 CLI、工程、UPM 和随包 Skill。详见 [Windows 安装、升级与诊断](docs/WINDOWS-INSTALL.md)。

### 前置条件

- 一个会动手干活的 AI 助手：**AI Mana / Claude Code** 或 **Codex**（下称 harness，AI 能跑命令、能改文件）；
- 一个能正常打开的 Unity 2022.3 工程；
- 本仓库的 GitHub 访问授权（私有仓库，向仓库所有者申请）。

### 最快路径：安装也交给 AI（推荐）

给 AI 服务的工具，安装配置也交给 AI——**你不需要打开命令行**。把 `<...>` 替换成实际值后，把这段话发给你的 AI 助手：

```text
请帮我安装并配置 upipe——一个让你能安全指挥 Unity Editor 的工具
（私有仓库 github.com/Kayungko/unity-pipe，我已有访问权限）。步骤：
1. 把仓库 clone 到本地，让 upipe 命令可用：优先从 Releases 下载 upipe.exe
   放进 PATH 里的目录；没有合适目录就新建一个（如 C:\Tools）并加入我的 PATH；
2. 从 Releases 下载适配包 tgz，给我要装的 Unity 工程装适配包：
   先用 --dry-run 给我看安装计划，我确认后再正式安装；
   工程路径：<我的 Unity 工程路径>
3. 安装你的 upipe 技能和全局安全规则，一条命令：
   upipe plugin install --apply-rules
   （它会自动装技能，并把规则追加进你的全局配置——AI Mana/Claude Code 的
   CLAUDE.md 与 Codex 的 AGENTS.md，改前自动备份，重复执行不会重复写入；
   如果我有需要双信道的工程，把路径 glob 告诉 AI，例如：
   --co-use-whitelist "E:\P4\SGAME_*" --co-use-depot //sgproj/trunk，
   没有就省略，AI 按最保守方式工作）；
4. 全部完成后告诉我怎么验证。
```

过程中你只需要做两件事：**看一眼第 2 步的安装计划并确认**，以及最后**打开 Unity Editor**。下载、配 PATH、装技能、贴规则、替换占位符——全部由 AI 完成。

> 💡 第 3 步的 `--apply-rules` 别让 AI 省掉：技能是「说明书」，规则是「安全守则」。只装技能不贴规则，AI 不知道「场景 / Prefab / 材质等文件禁止直接改」这条红线，可能绕过保护改坏工程文件。

### 验证

打开工程让 Unity Editor 运行，然后把这句发给 AI：

`帮我探活一下 Unity 编辑器`

它调用 `upipe status` 并报告 ready，即全链路打通 ✅

- 若 AI 说「不认识 upipe」：Codex 必须重开一个新对话才生效（AI Mana 当前窗口即可）；
- 想自己确认：`C:\Users\<你>\.claude\skills`（或 `.codex\skills`）里应有 `unity-pipeline` / `unity-router` / `unity-mcp-bridge` 三个文件夹。

### 想自己动手？（可选）

<details>
<summary><b>手动安装三步</b>——排查问题时用得上</summary>

**① 装 upipe**：到 [Releases](https://github.com/Kayungko/unity-pipe/releases) 下载 `upipe.exe` 放进固定文件夹（例 `C:\Tools`），`Win + I` 搜「编辑账户的环境变量」→ 环境变量 → 用户变量 `Path` → 新建 → 填文件夹路径；重开 PowerShell 输 `upipe status` 验证。开发者可 clone 仓库后 `go build -o dist/upipe.exe ./cmd/upipe`（需 Go 1.23+）。

**② 装适配包**（每个工程一次）：从 Releases 下载 `com.unity.pipeline-*.tgz`，然后：

```powershell
upipe pkg-install --project-path <project> --source <tgz路径> --dry-run   # 预览，无误后去掉 --dry-run
```

装好后打开该工程的 Unity Editor 即可（出现「P4 / p4 edit」提示是团队版本控制相关，个人项目忽略）。

**③ 装技能 + 贴规则**：仓库目录内执行 `upipe plugin install --apply-rules`——一条命令装技能并把规则追加进全局配置（改前自动备份；重复执行不会重复写入）。有 co-use 白名单工程就加 `--co-use-whitelist "E:\P4\SGAME_*" --co-use-depot //sgproj/trunk`，省略则按最保守的 pipeline-only 模式写入。

装完之后的变更——早期版本补规则、白名单事后调整、规则模板升级跟进——见 [harness/rules/README.md](harness/rules/README.md) 的「已部署机器的后续操作」；手动贴模板的老办法也在该文档。

</details>

### 升级 upipe（装过的人）

upipe 升级只需要替换 exe——不用 clone 仓库，一条 `gh release download` 搞定（前提：目标机器 `gh auth login` 过，仓库授权同一凭据即可，无需单独配 git clone 权限）：

```powershell
gh release download v0.1.12 --repo Kayungko/unity-pipe --pattern upipe.exe --pattern upipe.exe.sha256 --output <你放 upipe.exe 的目录> --clobber
upipe version   # 确认版本号已更新
```

- 回滚同理：把 `v0.1.12` 换成任意历史 tag 重新下载即可（Release 保留全部历史版本）；
- 下载后可校验：`Get-FileHash upipe.exe -Algorithm SHA256` 与 `upipe.exe.sha256` 内容比对；
- 适配包 tgz 同一个 Release 页面（`--pattern com.unity.pipeline-*.tgz`），装法见上面的 ②；
- 规则模板有更新的机器，顺手跑 `upipe plugin install --upgrade-rules`（见 harness/rules/README.md）。

### AI 提示词大全（日常这样用）

装完之后的使用方式就一种：**打开 AI 对话框，用大白话提需求**。下面加粗的句子都能直接复制发给 AI（把工程名、命名空间换成你自己的）：

**例 1 · 编译测试**

> **你**：**帮我编译这个工程，然后只跑 MyNamespace 下的编辑器测试。**
>
> **AI**：好的，我先确认编辑器在线，打开后台工作开关，然后触发编译、等它完成，再跑测试。⏳ Unity 窗口可能短暂卡一下（脚本重载，正常现象）。
> **AI**：编译通过，12 个测试全部绿色 ✅（若有失败会贴出报错并主动分析原因）

**例 2 · 改场景资产**

> **你**：**把 Main 场景里的 Canvas 改名为 BattleCanvas。**
>
> **AI**：（自动走正规流程打开场景、重命名、保存，不会绕过保护直接改文件）已完成 ✅

AI 会自动做的事（都写在技能里，你无需操心）：开工前探活、打开后台工作开关防止 Unity 失焦卡死、新建脚本后触发导入、编译/测试的等待与轮询、失败后读错误详情决定重试还是报错。

<details>
<summary><b>手动模式（可选）</b>——不想用 AI 时自己敲，也是排查问题的方法</summary>

```powershell
upipe status                                        # 编辑器在线？
upipe exec set_autotick --set enable=true           # 后台工作前必开（防失焦卡死）
#   ... 编辑 .cs 文件 ...
upipe recompile                                     # 触发编译并等待完成
upipe test --mode editor --filter MyNamespace       # 跑测试
upipe eval "return 2 + 2;"                          # 快速求值
upipe commands                                      # 浏览当前编辑器支持的全部命令
```

自动化验收可加 `--require-match`，让测试筛选零命中时退出 `20`。测试启动前会检查所有打开的场景，有未保存的场景时返回其名称或路径。

`upipe test` 默认返回完整结果。`--detail failures` 只保留失败用例及其诊断，`--detail summary` 只保留汇总和阶段计数。两种精简模式都需要等待测试完成，成功或失败仍由测试结果决定。

`exec run_script` 执行失败、`exec batch` 事务回滚时退出 `20`，原始诊断和逐步结果在 `error.data`。后台任务的最终退出码由 `upipe job <id>` 返回。

自定义命令可用 `PipelineCommandResult` 返回结构化失败和分级日志。`upipe exec` 和 `upipe job` 接收 `--log-level` 与 `--log-format json`，命令日志在结果就绪时写到 stderr。连接本地开发 Player 时，提交、等待和取消任务均使用同一个 `--player-path`。用法见 [自定义命令文档](package/com.unity.pipeline/Documentation~/creating-commands.md#structured-outcomes-and-logs)。

`upipe recompile` 等待编译结果，失败时退出 `20`，编译诊断见 `error.data.errors`。`--no-wait` 只提交请求，使用 `recompile_status` 查看编译结果。
在常驻 Editor 上使用 `upipe recompile --strict --json`（Pipeline `0.6.0-2022.38` 起）强制全量编译。Pipeline `0.6.0-2022.58` 起，后台 Editor 会在本次编译中导入新脚本。旧版先运行普通 `recompile` 导入新文件，再执行严格检查。即使文件未改动，编译警告也会返回 `20`，位置和消息在 `error.data.warnings`。严格模式等待完整结果，需要 Editor 处于 Edit Mode。v0.9.3 起，同步编译在收到带 Run ID 的成功编译结果后还会等待同一 Editor 的新域就绪。从 CLI v1.0.0 起，严格模式仅因警告失败时也会等待新域，仍返回 `20` 和原始警告。如果就绪检查失败，错误消息会注明。无需编译的 `up_to_date` 立即返回。`--no-wait` 保留原行为。编译状态查询遇到 401 时，仅在同一实例的连接信息更新后重查一次，认证仍失败返回 12，提交回执丢失时禁止自动重发。

`upipe status` 的 `server.phase` 报告可识别的 Editor 阶段，`server.editorState` 包含 Auto Refresh 及会话内代码加载次数。写命令发出后连接丢失时，退出码为 `11` 且 `error.data.outcome` 为 `unknown`。先检查 Editor 状态或实际写入结果，再决定是否重新执行。

### 比较 Git 或 P4 中的 Unity 资产

这些命令均可在 Editor 关闭时使用。Git 默认从当前目录读取，也可用 `--project-path` 指定 Git 仓库内的 Unity 工程目录。

```powershell
upipe asset-guid --at REV GUID --json
upipe asset-refs --at REV --under Assets/UI GUID --json
upipe asset-check --at REV --under Assets/UI --json
upipe asset-impact --from OLD --to NEW --json
upipe asset-impact --at REV --json
upipe asset-summary --from OLD --to NEW
upipe asset-summary --at REV --json
upipe asset-blame --at REV --node '/Root/Same[2]' --component BoxCollider --field /m_Size/x Assets/UI/Screen.prefab --json
upipe asset-conflict --base BASE --ours OURS --theirs THEIRS Assets/UI/Screen.prefab --json
upipe asset-diff --from OLD --to NEW Assets/UI/Screen.prefab --json
upipe asset-diff --from OLD --to NEW Assets/Config/Weapons.asset --json
upipe asset-merge-preview --project-path D:/Project --base BASE --ours OURS --theirs THEIRS --unity-yaml-merge "D:/Unity/Editor/Data/Tools/UnityYAMLMerge.exe" Assets/UI/Screen.prefab --json
upipe asset-diff --include-inherited --from OLD --to NEW Assets/UI/Screen.prefab --json
```

P4 用已提交的数字 changelist 作为 `--at`、`--from` 或 `--to`。这些命令都支持以下读取参数。P4 Suite 负责认证和路径编码。

```powershell
upipe asset-guid --at CL GUID --p4-root //depot/Project --p4-ops PATH_TO_P4_OPS_JS --p4-port SERVER --p4-user USER --p4-client CLIENT --json
```

GUID 解析范围为选定版本中纳管的 `Assets/` 和 `Packages/`。报告区分已解析、未解析、重复 GUID、只有元数据的资源以及 Unity 内建引用。未纳管的注册表包引用可能无法解析。

`asset-refs` 查找该版本中每个文本 Prefab 和 Scene 直接保存的对象引用，返回资产路径、节点、组件、字段和引用 File ID。嵌套 Prefab 的源引用和已保存的对象引用覆盖分别出现在对应字段中。覆盖还提供目标 GUID、File ID 和属性路径。被删资源的 GUID 仍可用于定位残留引用。用 `--under` 指定目录或单个资产可以缩小搜索范围。未读取的二进制资源或 Git LFS 指针列在 `skippedFiles` 中，此时 `complete` 为 `false`。零匹配使用正常成功响应。

`asset-check` 报告 `Assets/` 中文件和目录缺失的 `.meta`，以及纳管的 `Assets/`、`Packages/` 中的无效元数据、孤立元数据和重复 GUID。它还列出文本 Prefab、Scene 中无法按快照解析的 GUID 引用及字段位置。来自注册表包等未纳管依赖的 GUID 也可能无法解析。

`asset-impact` 将资产和元数据的版本变更放在 `changes`，通过已保存的 GUID 引用找出直接和间接受影响的 Prefab、Scene。引用此前已失效且位置不变时不会列入 `newlyInvalidReferences`。移动资产会显示原路径移除、新路径新增，并用同一 GUID 关联引用。单版本模式 `--at` 对比 Git 第一父提交，或 P4 上一个可见的已提交 Changelist。显式 `--from` 和 `--to` 比较两个快照。P4 按文件修订比较，提交了相同内容也可能列为变更。可用 `--under` 限定所扫描的 Prefab、Scene，变更清单和 GUID 仍取自整个项目快照。影响链如果经过限定范围之外的资产，使用全项目扫描可以看到完整链路。

`asset-summary` 默认输出可粘贴到 PR 或 CL 的 Markdown，也可使用 `--json` 取得完整报告。它先列新增失效引用，再汇总资产增删移动、直接修改的文本 Prefab 和 Scene 的节点、组件与字段，以及间接受影响的资产。移动按两侧唯一的 GUID 配对。`--under` 限定报告范围，移动只要有一侧匹配就会列出，两侧都在范围内时才比较移动资产的节点。间接影响保留对应的引用位置。

`asset-blame` 从指定版本的文本 Prefab 或 Scene 追溯已序列化字段。使用 `asset-diff` 提供的节点路径、组件类型和字段 JSON Pointer。同名节点可用 `[1]`、`[2]` 或 `--node-id` 区分。同类型组件有多个时，返回候选 File ID，可用 `--component-id` 指定。追溯过程中使用组件 File ID 和资产 GUID，纯移动和其他字段修改不会覆盖目标字段的历史。嵌套 Prefab 的继承字段可在源 Prefab 中查询，已保存的覆盖可查询实例的序列化字段。

`asset-diff` 和 `asset-summary` 支持文本 `.asset`。按文件内 File ID 匹配主对象与子对象，展开 YAML 序列中的索引和字段。Unity 打包成标量的原生数组保留序列化值。引用各侧提供 `target`，同文件引用显示对象名，外部引用显示各版本的路径及状态；JSON 中原有 `fileId` 和 `asset` 仍可读。目标移动或删除时，`asset-summary` 也会报告内容未编辑的文本 `.asset` 的引用变化。对二进制 `.asset`，`asset-diff` 返回 `20` 和格式提示，`asset-summary` 在覆盖范围中标记被跳过的版本并继续输出报告。

`asset-conflicts` 读取实际工作区的待解决状态。Git 使用索引的 stage 1/2/3，P4 读取指定 client 的 pending resolve。结果包含 Prefab、Scene 和 `.asset`。有三侧输入的文本 Prefab 或 Scene 可用 `--explain` 展开字段解释。报告的 `referenceContext: "asset_only"` 表示只读取涉冲突资产的内容，引用保留序列化值。

```powershell
upipe asset-conflicts --project-path D:/Project --explain --json
upipe asset-conflicts --project-path D:/Workspace/Project --p4-ops D:/Tools/p4-ops.js --p4-port PORT --p4-user USER --p4-client CLIENT --p4-root //depot/Project --unity-yaml-merge "D:/Unity/Editor/Data/Tools/UnityYAMLMerge.exe" --explain --json
```

`mergeable` 表示 UnityYAMLMerge 已在项目外试合并并验证候选。缺少一侧、三方字段冲突或 P4 有待决的删除等操作时，报告为 `needs_review`。二进制、LFS 指针和暂不支持的资产类型报告为 `unsupported`。无合并工具、三侧输入不足或无法完成预演时，报告为 `unknown`。扫描成功时退出码为 `0`，零冲突返回空数组。命令只读工作区和版本控制状态，试合并的临时文件会被清理。

`asset-resolve` 在 Git 工作区为单个未合并的文本 Prefab 或 Scene 生成计划。默认只预演。指定 `--method ours` 或 `--method theirs` 可以选用一侧的现有资产。`merge` 方法需要当前 Unity 版本的 UnityYAMLMerge，并要求预演生成干净的候选。

```powershell
upipe asset-resolve --project-path D:/Project --method theirs Assets/Scenes/Screen.unity --json
upipe asset-resolve --project-path D:/Project --method theirs --confirm --plan PLAN_ID Assets/Scenes/Screen.unity --json
```

确认时使用预演返回的 `planId`。计划绑定当前项目、Git 三方内容、工作区文件、`.meta`、选择的方法和候选 SHA256。应用前关闭 Unity Editor。应用成功后，目标文件写入候选内容，Git 索引中的目标条目变为已解决。其余 staged 改动和未解决记录原样保留。退出码 `2` 表示参数错误，`20` 表示拒绝应用或应用失败。

目标须有已跟踪且无冲突的 `.meta`。选取删除的一侧、需要 Git 自定义过滤的资产，以及非文本资产留给人工处理。如索引提交失败，命令尝试恢复工作区文件。若原文件暂时无法恢复，结构化结果给出 `recoveryPath`。

`asset-merge-preview` 复用 `asset-conflict` 的三侧快照参数。传入本项目 Unity 版本附带的 UnityYAMLMerge。命令在独立临时目录运行，关闭外部 fallback。成功预演返回 `status: "merged"`、候选路径、SHA256 和相对双方的字段差异。可用 `--output-dir` 指定项目外的现有父目录，默认使用系统临时目录。

冲突是预演结果，返回 `status: "conflicted"` 和退出码 `0`，并附三方分析及可用的原生冲突报告。只有通过工具和结构回读检查的结果才有 `candidate`。纯新增或纯删除无法交给原生三方工具，返回 `20`。参数错误返回 `2`，预演失败返回 `20`，超时返回 `21`。预演只输出候选文件，项目和版本库保持原状。

成功定位时，`lastChange` 包含 Git 提交或 P4 Changelist、作者、UTC 时间、当时路径以及字段前后值。Git 沿第一父提交，使用作者时间。P4 沿选定 depot 路径下的已提交文件修订，使用提交用户和时间。浅克隆、耗尽 `--limit`（默认 256 步）或历史资产无法读取为 Unity 文本时，返回 `history_insufficient`。缺失字段返回 `field_not_found`，资产路径不存在返回 `asset_not_found`。这些查询状态返回退出码 `0`。

`asset-conflict` 只读比较三个指定快照中同一相对路径下的文本 Prefab 或 Scene。按 File ID 和类型匹配节点、组件，再按 JSON Pointer 比较序列化字段。每条结果都携带 `base`、`ours`、`theirs`，缺失的一侧是 `null`，存在但值为空的字段是 `{"value":null}`。分类包括 `ours_only`、`theirs_only`、`same_change`、`independent_changes` 和 `conflict`。删除与修改相遇时会标记 `delete_modify`。不同 P4 depot 根目录可用 `--base-p4-root`、`--ours-p4-root` 或 `--theirs-p4-root` 覆盖共同的 `--p4-root`。

`hasConflicts` 表示已观察到的序列化冲突。数组按序列化索引比较，嵌套 Prefab 按保存的实例记录比较。扫描成功时即使存在冲突仍返回退出码 `0`。报告可用于人工评审，命令只读取快照。

这些命令以单个 `--json` 信封返回。完成扫描时退出 `0`，发现问题放在报告中。参数错误、读取失败和超时分别退出 `2`、`20`、`21`。二进制资源和 Git LFS 指针计入跳过清单。引用诊断验证资源 GUID 的解析状态，适用于版本库中可见的文本 Prefab 和 Scene。

差异支持 Unity 文本序列化的 `.prefab` 和 `.unity`，以类型和本地 File ID 配对节点及组件。同名兄弟节点按层级顺序标记，字段使用 JSON Pointer。嵌套 Prefab 实例以源资产名标识，实例的序列化覆盖和引用在实例下显示。资源移动会展示两边不同的路径，引用无法解析时保留原 GUID 和 File ID。资产本身改名可用 `--to-path` 指定新路径。

`--include-inherited` 递归读取两侧版本各自的源 Prefab，先应用内层覆盖，再应用外层覆盖。在额外的 `data.inherited.sources` 中，每条记录列出实例 File ID 链、源资产在两侧的状态和生效后的节点、组件、字段差异。材质槽和文本序列中的对象引用数组支持扩容、缩容、清空和按索引覆盖。已解析的本地对象引用返回源 File ID 和对应的 `instanceIds`。直接比较 Variant 时，`data.inherited.localNodes` 显示 Variant 添加到继承层级中的节点及其实际路径。源缺失时保留 GUID。无法可靠还原的覆盖（例如没有元素类型的紧凑编码数值数组）会列入 `issues`。

输入错误返回 `2`，版本读取或格式失败返回 `20`，读取超时返回 `21`。差异和未解析 GUID 是正常的查询结果，退出码为 `0`。

> 新建的 `.cs` 文件首次编译前需 `upipe eval "UnityEditor.AssetDatabase.Refresh();"` 触发导入——AI 技能已内置此处理，手动模式才需要你自己记。
</details>

### 升级（有新版本时）

```powershell
upipe pkg-status --project-path <project>           # 对比工程内版本 vs 仓库版本，再走 ② 安装
```

### CI 仓库体检

`repo-check` 检查指定 Git 提交（默认 `HEAD`）或 P4 已提交 CL。它读取版本内的 Editor 序列化设置、Unity `.meta`、UPM manifest 和 lock。Git 另外核对 `Assets/` 中实际 Git blob 的大小、所选提交的 `filter=lfs` 规则和 LFS 指针格式。P4 的 Git LFS 检查状态为 `not_applicable`。

```powershell
upipe repo-check --project-path D:/UnityProject --at HEAD --fail-on warning --lfs-min-mib 50 --json
upipe repo-check --project-path D:/UnityProject --base origin/main --at HEAD --json
upipe repo-check --project-path D:/UnityProject --p4-root //depot/UnityProject --p4-ops D:/Tools/p4-ops.js --p4-port PORT --p4-user USER --p4-client CLIENT --at 1234 --json
upipe repo-check --project-path D:/UnityProject --p4-root //depot/UnityProject --p4-ops D:/Tools/p4-ops.js --p4-port PORT --p4-user USER --p4-client CLIENT --base 1234 --shelved 1250 --json
```

`--fail-on error` 为默认值，`warning` 同时阻断警告，`none` 仅报告。达阈值时退出码为 `20`，完整列表在 `error.data.issues`。其他正常扫描返回 `0` 且使用 `data.issues`。直接依赖与 lock 中解析版本不同时给出警告，允许 Unity 正常调整解析版本。Git 属性检查需要 Git 2.40+，使用提交中的属性规则，要求 CI checkout 没有额外的 `.git/info/attributes` 规则。该命令检查版本库内指针及跟踪规则，LFS 远端对象可用性由 CI 的拉取步骤验证。


指定 `--base` 后，阻断阈值仅应用于本次新增的问题。Git 传基线提交或引用，P4 传同一 depot 的已提交基线 CL。JSON 保留当前版本的完整 `issues`，并在 `comparison` 中列出已解析的 `base` 和 `new`、`existing`、`resolved`。孤立 `.meta` 和 Git LFS 问题可按唯一 Unity GUID 跟踪移动。缺失或无效 `.meta` 等没有可靠 GUID 的问题按相对路径匹配。重复 GUID 组或缺失传递依赖组增加成员会计入新增问题。

P4 的 `--shelved` 将指定搁置变更叠加到显式提交基线 `--base` 上，检查新增问题。它读取 depot，无需 `sync` 或 `unshelve`。基线中被编辑、删除或移出的文件必须处在搁置时对应的修订。CI 账号需能完整读取 `Assets/`、`Packages/` 和 `ProjectSettings/`，可用覆盖这些目录的递归读权限。存在可能隐藏文件的权限排除、基线不匹配、搁置不可见或读取期间搁置发生变化时，命令失败。成功读取的搁置报告中，`shelf.digest` 标识本次检查范围内的搁置文件清单和内容校验值。原有 `--at` 和 JSON 契约保持兼容。

## 术语小词典

| 词 | 白话解释 |
|---|---|
| **upipe** | 本仓库出品的命令行小工具，AI 和你都用它指挥 Unity |
| **AI 助手 / Agent** | 会自己动手干活的 AI 软件，这里特指 AI Mana（Claude Code）和 Codex |
| **harness** | 上面那类 AI 软件的统称——给 AI 套上就能干活的一整套外壳 |
| **技能 skill** | 装进 AI 脑子的「upipe 使用说明书」，装完 AI 自己知道该敲哪些命令 |
| **规则模板** | 你要亲手贴进 AI 全局配置的「安全守则」：哪些工程能用哪些能力、哪些文件禁止直接改 |
| **适配包** | 让 Unity 2022 老工程听懂指令的插件（官方 com.unity.pipeline 的 2022 适配版） |
| **域重载** | Unity 改完代码自己重启一次脚本环境，窗口卡几秒属正常现象 |
| **P4 / Perforce** | 部分团队使用的版本控制工具；个人项目可忽略相关提示 |

---

## 给开发者

架构设计（为什么自维护、分层图、域重载、退出码契约）已拆至 **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)**。本节只留速查。

### 命令面

| 命令 | 说明 |
|---|---|
| `status` | 探活：端口文件实例 + 服务健康 + 编辑器状态 |
| `commands` / `commands --full` | 服务端命令索引 / 含参数 schema |
| `exec <name> [--set k=v] [--params JSON] [--job]` | 主通道，任意命令直通；`--set` 值自动做 JSON 标量类型推断 |
| `help <name>` | 精确显示当前 Editor 或开发 Player 中一条命令的参数、默认值以及副作用。支持 `--json` |
| `commands --group-by tag` / `help --group <tag> [name]` | 按 tag 浏览或在指定 tag 子树中查找精确命令。也可用 `--group-by package` 按程序集分组 |
| `build [--dry-run|--confirm] [--no-wait]` | 校验目标、场景和输出路径，或构建 Player 并等待对应的 BuildReport |
| `build-run --config NAME --output-dir DIR` | 构建并启动 Windows 开发 Player，留存启动场景主相机截图和两份日志 |
| `player-run --player-exe PATH --output-dir DIR` | 复跑已有 Windows IL2CPP 开发 Player，留下启动截图和 Player 日志 |
| `dialog` | 从 Editor 读取已识别的模态对话框，主线程被阻塞时也可查询 |
| `eval "<code>"` / `eval-file <path>` | C# 求值，支持 `await` 和 `--dry-run`。用 `--job` 提交可取消的后台任务 |
| `recompile [--strict \| --no-wait]` | 触发编译并轮询 `recompile_status` 至终态，可将编译警告作为失败 |
| `test [--mode] [--filter] [--no-wait]` | `run_tests` 异步 + `test_status` 轮询 |
| `watch test --filter NAME --output-dir DIR` | 保存脚本后自动编译和执行过滤后的测试，每轮归档 NUnit 和日志 |
| `audit [--no-wait]` | Project Auditor 扫描 + 轮询 |
| `job <id>` / `job-cancel <id>` / `progress` | 分离式 job 模式与进度 |
| `pkg-status` / `pkg-install [--prune]` | 适配包版本查询 / diff 计划安装（P4 只读目标拒绝；`removed`=不在 tgz 里的残留文件，默认只报告不删，`--prune` 才实际删除） |
| `plugin install` | 安装 harness 技能到双 harness |
| `plugin-uninstall` | 对称卸载：技能目录移入 backup（不硬删）；`--remove-rules` 额外剥离 CLAUDE.md/AGENTS.md 里的管理块 |
| `instances [--all] [--prune]` | 列出本机已知的运行实例；`--prune` 清理登记表里已失效的工程路径 |
| `version` | CLI 版本 + git commit + 构建时间 + vendored 适配包版本 |

未封装的服务端命令一律走 `exec` 直通——这正是薄客户端契约：**子命令只封装等待策略，其余零改动跟进**（完整退出码表与信封格式见 [架构设计](docs/ARCHITECTURE.md)）。

### 异步脚本求值

```bash
upipe eval 'await Task.Delay(100, cancellationToken); return Application.unityVersion;' --json
upipe eval-file Scratch.cs --dry-run --json
```

`--dry-run` 返回编译诊断，且不会加载程序集或执行脚本。诊断的行和列从 0 开始，对应输入代码或文件。`await` 后默认回到 Unity 主线程。异步代码可将 `cancellationToken` 传给它等待的任务，响应求值超时或 `job-cancel`。代码需要主动配合取消，已经执行的副作用不会回滚。原同步调用保留既有回包。只编译和异步求值失败返回 `20`，到达求值时限返回 `21`，已取消的后台任务返回 `22`。

### 构建与卡点排查

```bash
upipe build --dry-run --target StandaloneWindows64 --scene Assets/Main.unity --output-path Builds/Game.exe --json
upipe build --confirm --target StandaloneWindows64 --scene Assets/Main.unity --output-path Builds/Game.exe --option Development --json
upipe dialog --json
```

`build` 默认等待同一 build ID 的报告。用 `--no-wait` 获取排队 ID，再查询 `exec build_status`。CLI 超时后，Editor 可能仍在构建，应按原 ID 查询，避免重复提交。`--profile` 需要 Unity 6，由配置决定构建目标和场景。Unity 2022 会明确拒绝该参数。

Pipeline `0.6.0-2022.39` 起，只有主 Editor 恢复构建队列。资产导入进程启动时不会把正在执行的构建标为中断。构建失败和队列中断都返回退出码 20，前者在 `error.data` 中有 `status=completed` 和 `result=Failed`，后者有 `status=interrupted`。两者均保留原 `buildId`。

`dialog` 返回当前可识别的对话框。可检测性依赖 Editor 版本和平台，`available=false` 表示当前实例没有检测能力。Unity 2022 Windows 可报告已识别的原生模态标题。

### Profiler 排查

在运行同版本 Editor 的工程根目录录制或读取 `Library/Pipeline/Profiles/` 下的 `.data`。用 `profiler_targets` 找到开发 Player 的 `player_id`，省略该参数时录制 Editor。也可以在 Unity Profiler 中先直接连接，再选用 `profiler_targets` 标记为 `current` 的 Player。

```bash
upipe exec profiler_record --set file=perf.data --set player_id=PLAYER_ID --set gc_callstacks=true --set confirm=true
upipe exec profiler_record_status --json
# 如需提前保存，在录制期间调用
upipe exec profiler_record_stop --json
upipe exec profiler_session --set file=perf.data --set confirm=true --json
upipe exec profiler_summary --set session_id=SESSION_ID --set frame_budget_ms=16.67 --json
upipe exec profiler_rank_frames --set session_id=SESSION_ID --set top=10 --json
upipe exec profiler_frame_paths --set session_id=SESSION_ID --set frame=FRAME --json
upipe exec profiler_gc_callstacks --set session_id=SESSION_ID --set frame=FRAME --json
```

已有帧时，`profiler_record_stop` 保存到开始录制时指定的文件。重复调用返回同一份保存结果。首帧还未到达时，录制继续运行，可稍后再停止。`profiler_cancel` 结束录制并放弃保存。域重载会结束正在进行的录制。

用 `profiler_session` 返回的 `sessionId` 替换示例中的 `SESSION_ID`，用 `slowFrames` 或排序结果中的 `frame` 查看热点。会话复用当前已加载的历史。切换捕获或外部替换历史后，覆盖已有历史需显式传入 `confirm=true`。域重载或重启后要重新打开会话。`profiler_close --set session_id=SESSION_ID` 可注销会话，Profiler 窗口保留当前历史。排序、热点和 GC 栈仍支持原有的 `file` 参数。

`profiler_summary` 默认统计整份捕获。可用 `first_frame` 和 `last_frame` 指定含首尾的区间。帧时间超过预算才计入超预算帧，默认预算为 60 FPS 对应的帧时间。中位数和 P95 取升序数据中下标为 `floor((样本数 - 1) × 分位数)` 的值，超预算比例以有效帧为分母。GC 统计用有分配数据的帧计数，整个区间缺少 GC 数据时返回 `null`。

将修复前后的 `upipe exec profiler_summary --json` 输出各自保存，再离线对照。

```powershell
upipe profiler-compare --before before-summary.json --after after-summary.json --json
```

`delta` 按修复后减修复前计算，并保留两边的帧范围、有效帧数和慢帧编号。预算不同则超预算差值为 `null`。预算相同但有效帧数不同，仍可比较超预算比例的百分点变化。GC 缺测以 `null` 表示，实测零值仍为 `0`。GC 总量差值仅在双方有效 GC 帧数相同时返回。命令成功即返回 `0`，差值可由调用方按自己的阈值判断。

要定位差异来自哪个热点，可一起保存同一会话、同一帧段的 `profiler_rank_markers --json` 结果。

```powershell
upipe profiler-compare --before before-summary.json --after after-summary.json --before-markers before-markers.json --after-markers after-markers.json --json
```

热点按 marker 名、线程组和线程名配对，直接比较每个有效帧的调用数、自身耗时和覆盖耗时。按覆盖耗时差的绝对值排序，原始线程 ID 及 `peak.frame`、`peak.threadIndex`、`peak.sampleIndex` 可用于回查 `profiler_frame_paths`。单侧有记录或线程身份有歧义时，保留来源行，`delta` 为 `null`。两次排名应使用相同的筛选条件和 `top`，结果同时记录输入中的匹配项数和实际返回项数。

用 `metric=gc_bytes` 按录到的分配字节排序。帧内标记链来自 Profiler 样本树，GC 调用栈来自录制时保存的堆栈，未解析的符号仍带有地址。GC 调用栈需在录制时开启，会增加采样开销。

用 `profiler_threads` 查看某帧的线程 ID 和线程索引。用 `profiler_rank_markers` 汇总含首尾的 1–300 帧，按累计自身耗时排序，同名 marker 按线程分别统计。用 `thread_id` 限定线程，用 `--params '{"exclude_markers":["WaitForJobGroupID"]}'` 排除精确名称。将结果 `peak` 中的 `frame`、`threadIndex` 和 `sampleIndex` 分别传给 `profiler_frame_paths` 的 `frame`、`thread` 和 `sample_index`，即可读回原始标记链。

`profiler_overlaps` 用 `marker` 和 `other_marker` 查看两个 CPU marker 样本的时间重叠。通过 `session_id` 或 `file` 读取同一个捕获，用 `first_frame` 和 `last_frame` 选择含首尾的 1–300 帧，并可用 `thread_id` 和 `other_thread_id` 各自限定线程。`top` 只限制返回的配对明细，`pairCount` 和 `overlapNs` 仍按所有重叠计算。逐帧覆盖按交集并集去重，区间相接时没有重叠。同名 marker 可比较不同样本，单个样本不会与自身配对。时间点用十进制纳秒字符串，耗时用纳秒数值。缺帧或指定线程缺失时，逐帧状态为 `missing_frame` 或 `missing_thread`，`overlapNs` 为 `null`。有数据而无重叠时为 `0`。用配对的 `frame`、`threadIndex` 和 `sampleIndex` 可在 `profiler_frame_paths` 中回查。

用 `profiler_counters` 枚举捕获里记录的非 GPU 计数器。传入 `counters` 可按名称或 `类别/名称` 查询统计，`per_frame=true` 同时返回逐帧值。值和统计使用 Unity 的原始单位，例如 `TimeNanoseconds` 或 `Bytes`。`available=false` 和 `value=null` 表示该帧没有可用的数值。用 `profiler_marker_info` 查询某帧的 marker 定义，包括类别、原生标志，以及 Unity 记录的元数据字段、类型和单位。

`totalMs` 是所有匹配样本的含子样本时长之和，嵌套样本可能重复计时。`coveredMs` 取同一线程、同一帧内时间区间的并集，再跨帧求和。不同线程可能并发，线程之间的时长不能相加作为经过时间。

本机内存快照要求构建 Development Player 时启用 Pipeline Runtime。启动后，`--player-path` 指向 Player 的工作目录。

```bash
upipe --player-path PLAYER_WORKING_DIR exec player_memory_snapshot --set file=player.snap --set confirm=true --json
upipe --player-path PLAYER_WORKING_DIR exec player_memory_snapshot_status --json
```

快照写入 Player 持久数据目录下的 `Pipeline/Profiles/`，完成回包包含完整路径及构建 GUID。

### 适配包维护（package/）

- **`0.6.0-2022.23`** 基于官方 `0.6.0-exp.1`（revision `27af91a9`），面向 Unity 2022.3。包括部分官方 1.0.1 的 Editor 生命周期、异步等待、Console、截图、Prefab 寻址和 Profiler 能力。详见 [package/ADAPTATION-2022.md](package/ADAPTATION-2022.md)。
- `pkg-install` 将适配包作为 embedded 包安装到工程，由 Unity Package Manager 从本地包加载。
- `upstream/` 原始基线（只读） · `com.unity.pipeline/` vendored 唯一真相源 · `patches/` 自动生成的适配补丁快照
- 构建：`go run ./package/build` → `dist/*.tgz` + SHA256（剔除 Tests/ 与失效签名）

### Harness 插件包（harness/）

三个技能（`unity-pipeline` / `unity-router` / `unity-mcp-bridge`）随仓库维护，一条命令安装到 AI Mana（`~/.claude/skills`）与 Codex（`~/.codex/skills`）双侧；AI Mana 当前会话即热加载，Codex 需新会话。安装后提示会引导贴规则模板（见「快速开始 ③」）。

- `unity-pipeline`：主力手册——编译、测试、改资产都靠它
- `unity-router`：前台调度——判断当前任务走哪条信道
- `unity-mcp-bridge`：外协守则——仅白名单工程适用的 MCP 信道使用规范

co-use 白名单机制、序列化资产红线、MCP 8080 契约均维持既有全局治理不变（规则模板见 [harness/rules/](harness/rules/README.md)，两侧须手动镜像）。

### 开发与测试

```powershell
go build ./...      # 构建
go vet ./...        # 静态检查
gofmt -l .           # 格式检查（CI 门禁；非空输出即 fail）
go test ./...       # 协议单元 + httptest mock 端到端 + 分层 lint
```

带版本信息的发版构建（`upipe version` 会回显）：

```powershell
go build -ldflags "-X github.com/Kayungko/unity-pipe/internal/commands.Version=v0.1.12 -X github.com/Kayungko/unity-pipe/internal/commands.Commit=$(git rev-parse --short HEAD) -X github.com/Kayungko/unity-pipe/internal/commands.BuildDate=$(Get-Date -AsUTC -Format o)" -o dist/upipe.exe ./cmd/upipe
```

**正式发版由 `Release` 工作流发布 GitHub 草稿。** 在 `main` 的发布提交上构建并验收 Windows CLI 与 UPM，保留验收原件。准备 Linux amd64、macOS amd64 和 macOS arm64 二进制，将五个产物及其 `.sha256` 和 `SHA256SUMS` 一起上传到以完整提交 SHA 为 target 的 `vX.Y.Z` 草稿。保留标签创建给发布步骤，在 Actions 中选择 `main` 运行 `Release`，填入版本及验收记录里的 Windows CLI 和 UPM SHA256。工作流核对提交的 CI、草稿和附件校验值，发布后回下载逐一比对。

Go 工具链 ≥ 1.23；无 CGO、无第三方依赖、无生成代码。

## 目录

```
unity-pipe/
├── cmd/upipe/          入口（只做分发）
├── internal/
│   ├── cli/            参数分发 · 信封渲染 · 退出码
│   ├── commands/       子命令等待策略
│   ├── protocol/       纯逻辑协议层（零 IO，移植边界）
│   └── transport/      net/http（唯一 IO 点）
├── package/            适配包：upstream 基线 + vendored + 补丁 + 构建器
├── harness/
│   ├── skills/         技能源（三技能）
│   └── rules/          全局规则模板（claude.md / agents.md + 变量表）
├── assets/             logo 与配图
├── docs/               ARCHITECTURE.md · PROTOCOL.md · MIGRATION.md · RECIPES.md · BACKLOG.md
└── layering_test.go    分层依赖 lint（强制执行）
```

## 文档

- **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)** — 架构设计：为什么自维护、客户端分层、域重载跟随、退出码契约
- **[docs/PROTOCOL.md](docs/PROTOCOL.md)** — Pipeline HTTP 协议实测参考（端点、端口文件、域重载行为、job 模式、双重编码陷阱）
- **[docs/MIGRATION.md](docs/MIGRATION.md)** — 从 rocwood / 官方 CLI 迁移；后续编辑器管理能力迁移路线
- **[docs/RECIPES.md](docs/RECIPES.md)** — Agent 实测配方：回包判据、三种守门模式、eval 禁忌、大规模普查策略（只收实测判据，未验证项单列）
- **[docs/BACKLOG.md](docs/BACKLOG.md)** — 深度评审沉淀的非阻塞项清单，完成一项划掉一项
- **[版本开发计划](docs/RELEASE-PLAN.md)** — 已发布基线、后续开发顺序及各版验收标准
- **[package/ADAPTATION-2022.md](package/ADAPTATION-2022.md)** — Unity 2022 适配全记录
- **[harness/rules/README.md](harness/rules/README.md)** — 规则模板使用说明与变量对照表

## 许可 ⚠️

- **upipe 代码**（`cmd/` `internal/` `harness/` `docs/` `scripts/`）：[MIT](LICENSE)
- **`package/` 内的 com.unity.pipeline**：版权归 Unity Technologies，**不适用 MIT**

> 🔴 **本仓库必须保持 PRIVATE**——含 Unity 包再分发内容，禁止转为 public；`dist/*.tgz` 仅经私有 Release 分发。公开分发 upipe 时需剥离 `package/`。详见 [LICENSE-NOTES.md](LICENSE-NOTES.md)。
