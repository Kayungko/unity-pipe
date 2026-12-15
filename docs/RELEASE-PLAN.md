# unity-pipe 版本开发计划

## 当前版本与下一步

**[v1.0.0 已发布](https://github.com/Kayungko/unity-pipe/releases/tag/v1.0.0)**，提交 [6f3ea39](https://github.com/Kayungko/unity-pipe/commit/6f3ea399d0f8a51f6c0901657bf746bdaef94995)，UPM `0.6.0-2022.58`。[三平台 CLI CI](https://github.com/Kayungko/unity-pipe/actions/runs/49324409956) 和[发布流程](https://github.com/Kayungko/unity-pipe/actions/runs/49328192337)通过，11 个附件已回下载核对 SHA256。

- **正式包回装**　在 Windows x64、Unity 2022.3.23f1 隔离环境从 `.57` 升至 `.58`，再次安装 514 个文件无变更。严格编译发现新增错误和跨程序集警告时返回 20，修复后恢复 0。双模式测试合计 3/3 通过，另测测试失败和构建失败。Windows IL2CPP 开发 Player 成功启动、截图并退出。
- **证据范围**　异机离线报告、自托管 Runner 和独立 P4 的阶段结果见下方历史记录。正式包回装只覆盖上述实测路径。新会话收到全局提示，严格无上下文的 AI 独立验收仍未证实。干净 Windows 整机作为可选项，macOS 和 Linux 的 CLI CI 单列。

### P0 · 对齐 Pipeline Skill 分发

外部分发版 1.0.3 按 v0.9.3 和 UPM `.57` 编写。1.0.4 已按 [v1.0.0 随包 Skill](https://github.com/Kayungko/unity-pipe/blob/v1.0.0/harness/skills/unity-pipeline/SKILL.md) 制作本地候选，独立于 CLI 补丁发布。v1.1 的新参数只在开发版随包指引中提供。

**验收进度**　已在隔离环境验证 `.57` 先普通编译再严格检查、`.58` 直接严格检查，两者均能报告错误并在修复后恢复。离线报告核对了 12 张成功样例截图和 7 张失败样例截图，原失败步骤为 7，退出码为 20。安装器使用本地 ZIP 完成首次安装、标准升级和重复检查。在受管目录另加 `.local/context.json` 时，安装器保留文件并要求人工核对，未自动升级。尚未发布，线上索引和新会话待验收。

1. 明确 CLI、工程内 UPM、Skill 三者的版本。用 `.57` 和 `.58` 分别验证新增脚本的导入步骤及 `recompile --strict` 的失败与恢复。
2. 补 `report-export` 的可执行示例。分别导出成功和失败的序列，核对 HTML 的 SHA256、原始 `sequenceExitCode`、`failedStep` 与截图校验结果，默认不含日志。
3. 在隔离安装目录验证首次安装、从 1.0.3 升级和重复安装。核对分发索引与包摘要，本地配置不变。以新会话验证动态发现及错误恢复，注明是否有额外上下文。通过后独立安排分发。

### v1.1 · 让 AI 准确修改大型场景和 Prefab

按[官方能力对照](OFFICIAL-CAPABILITIES.md)推进。**第 1 至 3 项已通过本地隔离验收，下一项为 AI 端到端验收**。UPM 候选 `0.6.0-2022.61` 提供[局部查询、精确定位和同组件多字段修改](RECIPES.md)，以实际实例的命令目录为准。

- **同组件修改**　在 Windows x64、Unity 2022.3.23f1 隔离 Editor 中，用 `set_serialized_fields` 一次修改嵌套组件的整数、字符串、向量分量、数组元素、枚举和同文件引用。外层 Prefab 一次保存并重载，只变更外层文件。另测修改嵌套源和场景实例。场景显式保存重开后，逐项核对原值、覆盖归属、12 个全局 ID、脚本与源资产 GUID，Missing Script 为 0。
- **失败恢复**　21 个拒绝用例均返回 20，含原值变化、第二项错误、应用期间回读不符、错误归属和事务批处理。3 次保存后注入反序列化差异，回滚后 8 份文件哈希不变，打开场景中原有覆盖和脏状态保持不变。7 项 EditMode 测试通过。仅支持一个组件的标量叶字段和引用，整组数组或跨组件修改不在本轮范围。未复测 Player。

- **精确定位**　在 Unity 2022.3.23f1 隔离 Editor 中同时打开两个场景。同一路径返回 3 个节点、6 个 BoxCollider。用 `resolve_target` 按场景与全局 ID 复核，6 个字段值中仅目标从 14 变为 94，随后恢复。嵌套 Prefab 源和场景实例各识别 4 个组件。根子同名、同级重名、禁用节点和只有后一个分支包含目标的情形均已核对。
- **重载与失效**　重开场景、重启 Editor、严格编译域重载后均按全局 ID 复核。替换为同名、同位置、同组件顺序的新对象后，旧 ID 复核和写入均失败。含无效旧实例 ID 和歧义操作的 25 个拒绝用例均返回 20。只读查询未改变选中项和场景脏状态，两份场景、两份 Prefab 和对应 `.meta` 共 8 份哈希不变。4 项 EditMode 测试通过。本轮仅涉及 Editor 定位，未复测 Player。

- 在 Windows x64 和 Unity 2022.3.23f1 上，使用 v1.0.0 CLI 对同一场景分别查询 `.58` 和 `.59`。排除重开后变化的实例 ID，默认结果一致。候选版默认和只传路径的结果相同。1,009 个节点的完整 JSON 信封为 131,239 字节。选取弹窗、限深 1 并关闭组件后为 4 个节点、726 字节。该数据仅描述本样例。
- 核对嵌套 Prefab、根子同名、同级重名、禁用节点、截断和顺序。12 项非法调用均返回 20。场景、两份 Prefab 及各自 `.meta` 共 6 份 SHA256 不变，选中项与场景脏状态不变。4 项 EditMode 测试和 Windows IL2CPP 开发包构建通过。未启动 Player。隔离工程及最近项目记录已清理。

| 顺序 | 交付内容 | 验收标准 |
| --- | --- | --- |
| 1 · 局部查询 | 增加 `root`、`depth`、`include_components`。`root` 支持已打开场景中的节点、Prefab 资产或其子节点，与 `path` 互斥。 | 以至少 1,000 个节点的隔离场景和嵌套 Prefab 验收。无参及只传 `path` 与旧版结果一致。深度 0 只返根，1 包含直接子节点，省略时展开全部，负数和互斥参数明确拒绝。仅实际截断的节点返回 `childCount`。关闭组件时省去字段和组件枚举。核对顺序、禁用节点、节点数和 JSON 字节数，局部结果不含无关分支。 |
| 2 · 精确定位 | 把查询结果用于读取节点、组件和字段，复用现有解析器。 | 加载两份含同名节点的场景，覆盖同级重名、根子同名、重复组件和嵌套 Prefab。歧义返回可区分的候选，明确指定后只命中一个目标。重载后重新解析，旧实例 ID 不能直接作为写入依据。只读查询不改选中项、场景脏状态或源文件。 |
| 3 · 修改与回读 | 复用已有单字段入口，先支持同一目标内多字段预检与一次保存。分清场景实例、Prefab 局部覆盖和嵌套源。 | 写前检查类型、原值和目标归属。第二项非法、原值已变化或应用中途失败时不留下部分修改。Prefab 经 `LoadPrefabContents`、`SaveAsPrefabAsset`、卸载和重载后检查字段、引用、覆盖归属及 Missing Script。场景显式保存重开后核对。失败时复核源文件、`.meta` 哈希与场景脏状态，成功时仅预期目标变化。 |
| 4 · AI 端到端验收 | 同步命令元数据、CLI 帮助、随包及分发 Skill 示例。 | 新会话仅用已安装指引与动态发现，完成局部查找、消歧、读取、修改、保存重载和截图。对旧包能识别缺少参数并降级。模拟写完丢回包，结果未知时不重复写入。 |

**共同约束**　沿用 `--json` 单信封和现有退出码。每项保留成功及失败样例，比较升级前后的调用结果。只在新建的 Unity 2022.3.23f1 隔离工程验收，按 [AGENTS.md](../AGENTS.md) 归档证据、回收进程并清理工程和 Unity Hub 条目。SGAME 保持现状。

### 后续里程碑

| 版本 | 用户目标 | 达标条件 |
| --- | --- | --- |
| **v1.2 · 视觉验证** | 一次看清界面在不同状态和分辨率下的变化。 | 同一 UI 在两种分辨率和至少两种状态下，对齐动画采样时点、截图和断言。注入一处局部错误，离线报告能定位节点、区域和差异图。错帧或缺图不能判通过。 |
| **v1.3 · 运行诊断** | 解释点击后无响应、状态未切换或场景切换失败。 | 在 Editor Play Mode 与 Windows IL2CPP 开发 Player 复现遮挡、禁用和状态超时。关联操作、节点状态、日志、帧和截图。断连时明确最后确认的步骤，缺失数据单列。 |
| **v1.4 · 自动化接续** | 让长流程从已确认的进度继续，保留构建依据。 | 复用现有等待与工作流。在包操作域重载、测试和构建期间模拟断连，核对原 ID、后续命令可用性、取消及无重复写入。归档 NUnit、构建报告和失败步骤，导出失败与构建失败分开报告。 |
| **v1.5 · 性能复测** | 确认同场景修复是否改善 CPU、GC 和内存表现。 | 固定场景、输入和采样窗口，对照修改前后慢帧、调用链、分配与内存。停帧有界退出，恢复原自动更新状态，区分缺测与零值。 |

补丁号按实际交付确定，v1.0.x 优先处理使用中发现的回归。GPU 继续暂缓，Git / P4 维持已有能力。多人角色、地形、云端预览和云构建另行评估，详见[取舍依据](OFFICIAL-CAPABILITIES.md)。

## 历史里程碑与验收记录

以下保留当时的目标与验收条件。当前版本和未验证范围见文首。

unity-pipe 的 v1.0 目标是在 **Windows x64 和 Unity 2022.3.23f1** 上，让 AI 完成从修改、验证到交付的本地工作流。以官方 Unity CLI 和 Pipeline 1.0 的能力为参照，用实际工作流验收。macOS、Linux 的 CLI 构建与 CI 结果单独记录，Unity Editor 或 Player 的平台支持以实机验收为准。 [Unity CLI 命令参考](https://docs.unity.com/en-us/unity-cli/reference/editor-project-commands) · [Unity Pipeline 1.0](https://discussions.unity.com/t/unity-pipeline-1-0-0-is-out/1741740)

| 阶段 | 对齐的官方能力 | 完成标准 |
| --- | --- | --- |
| **v0.2 · AI 驱动本地开发** | 命令清单、Skill 安装、Editor 启动与连接、脚本编译、测试和本地构建。 [官方命令参考](https://docs.unity.com/en-us/unity-cli/reference/editor-project-commands) | 在干净的 Windows 环境中，用发布包安装 Skill、连接或启动指定工程。修改 C# 后能一键编译、读取编译诊断、接续异步测试、构建并启动 Player。归档 JSON、NUnit、Editor 和 Player 日志，复验失败后能恢复。 |
| **v0.3 · 资产制作与视觉验收** | `.unitypackage` 内容查看、导出与导入，以及 Scene Preview 的预览体验。Unity 2022.3 使用本地预览 Player。 [官方资产命令](https://docs.unity.com/en-us/unity-cli/reference/editor-project-commands) · [官方 Scene Preview](https://discussions.unity.com/t/unity-pipeline-1-0-0-pre-1-is-out/1741564) | 用一个含嵌套 Prefab 与 UGUI 的样例跑通资产包检查、导出、导入隔离工程、修改并保存重载、前后截图和离线报告。核对跨工程 GUID、依赖引用、画面变化和报告可移植性。 |
| **v0.4 · 运行时问题诊断** | Profiler 捕获分析、慢帧定位、热点调用链和 GC 分配诊断。复用已有的内存快照能力。 [官方性能诊断](https://discussions.unity.com/t/unity-pipeline-1-0-0-pre-1-is-out/1741564) | 用含可重复卡顿的 Windows IL2CPP 开发 Player，从捕获定位具体慢帧及相关调用或分配，修复后重跑同一场景并对照两次记录。报告保留帧号、样本及指标，区分缺测和实际零值。 |
| **v0.5 · 运行时自动化** | [运行时输入和状态](https://docs.unity3d.com/Packages/com.unity.pipeline@1.0/manual/commands/runtime.html) | 在 Editor Play Mode 和 Windows IL2CPP 开发包中操作游戏，等待结果、验证 UI 状态并归档失败现场。 |
| **v0.6 · AI 接口** | [命令分组、参数、效果和结果](https://docs.unity3d.com/Packages/com.unity.pipeline@1.0/manual/creating-commands.html) | 新会话能按目录识别 Editor 和 Player 能力、参数、读写效果及失败原因。内置命令逐个核对效果，旧名称、数字枚举语义和退出码保持兼容。 |
| **v0.7 · 资产实时预览** | 本地连续预览和 UI 对照 | 同一个预览 Player 连续加载不同版本的资产，核对动画时点、多分辨率、截图差异、源资产哈希及退出回收。 |
| **v0.8 · 连续工作流** | 等待、文件监听和 CI | 保存后串行编译、测试、预览和构建。按原 ID 接续等待，超时和重连不重发写操作，失败后修复可续跑。 |
| **v0.9 · 整体回归** | 跨阶段联测 | 同一对候选包完成下列八组验收，保留已知限制和可重复的样例。 |
| **v1.0 RC → 正式版** | [本地工具安装升级](https://docs.unity.com/en-us/unity-production-pipeline/local-tools-cli)与团队交付 | Windows 隔离安装和真实自托管 Runner 分别出具证据。锁定候选包、提交和 SHA256，列明平台、Unity 版本、输入后端和已验证能力。 |

### v0.9 至 v1.0 阶段目标

| 阶段 | 交付目标 | 验收标准 |
| --- | --- | --- |
| v0.9.1 | AI 独立使用与随包 Skill | 检查 CLI、Editor、Player 目录与参数。新会话仅凭安装后的 Skill 和动态发现，完成 Prefab 读取、错误恢复、单次写入、重载回读、截图、编译及双模式测试。记录上下文来源，有历史提示的会话单列。 |
| v0.9.2 | Windows 安装升级 | 在本机隔离目录首次安装，从旧版升级并复装。核对三件套版本、哈希和零重复写入，验证诊断和安装指南。 |
| v0.9.3 | 编译重连与后台 Player 截图 | 验证升级后连续严格编译、失败恢复、真正的认证失败和多实例隔离。仅重查同一次操作的只读状态，丢失写回执不重发。Windows IL2CPP 后台启动不切换用户桌面，核对 `source=screen`、像素、超时取消与进程回收。 |
| v0.9.4 | 团队交付 | 先做异机离线报告，再验证授权的 Windows 自托管 Runner 及独立 P4。Runner 覆盖测试、构建、启动与失败归档。 |
| v1.0 RC → 正式版 | 冻结候选与支持范围 | 同一提交和同一套包跑完八组验收，按下表补证，三平台 CI、回装及发布附件逐件校验。 |

小版本按实测缺口调整。主验收平台为 Windows x64 和 Unity 2022.3.23f1 IL2CPP，Mono 单列，GPU 暂缓。只使用隔离工程。

### v0.9.4 离线报告验收

1. 从已有的成功和失败序列报告开始。接收人只拿到交付文件，在未安装 Unity 和 CLI 的环境中断网打开，能看见操作顺序、失败步骤、原因和对应截图。像素断言使用原始 PNG，核对字节摘要。
2. 在含中文和空格的新目录打开，原路径不可用时仍可查看。缺图、损坏、越界引用必须明确拒绝，避免带出源工程和无关文件。保留原报告与既有命令行为。
3. 分开记录本机离线浏览器复测与另一台机器的实际验收。异机记录包含系统、浏览器、交付物 SHA256、离线打开结果与截图核对。没有第二台机器证据时保持待验收。

**Windows 安装验收口径（2026-12-13 起）**　干净 Windows 为可选补验，未执行单列为未验证，不阻塞 RC 或正式发布。必验项为现有 Windows 的全新 CLI 目录、空 Skill 目录、隔离 Unity 工程、旧版升级、相同内容复装、损坏诊断与恢复。显式指定目录，排除既有安装、配置和缓存的影响。下方历次验收的待办按此口径执行。

### v0.9.4 异机验收记录（2026-12-14）

- [公开合成样例](https://github.com/Kayungko/unity-pipe/actions/runs/49282065537)（`d53491b`）由 Windows 托管 Runner 构建 CLI 并导出，独立 Linux Runner 接收后用 Chrome 断网复核。成功、像素不符、超时、取消四份报告分别保留 0、20、21、22。每页只读取一个 HTML，31 张图片与发送端摘要一致。
- 隔离 Unity 2022.3.23f1 Windows IL2CPP 的四份实际报告由 `86c1bd2` 导出，另经私有渠道传至 Linux 托管 Runner。Chrome 158 离线验证 4 份 HTML 及 31 张原图，失败链接定位第 7 步，屏幕原帧位置 (243,356) 读到 `#49E0A8`，与断言记录一致。浏览器置于离线模式，机器本身仍可连接 Actions 传输结果。

### v0.9.4 Windows Runner 与独立 P4 验收（2026-12-14）

Windows x64 使用 CLI `v0.9.4-dev.1`（`86c1bd2`）、UPM `0.6.0-2022.57` 和 Unity 2022.3.23f1。以下结果仅覆盖开发包，最终候选仍需三平台 CI 和同包回归。

| 私仓一次性 Runner 用例 | 测试 | 构建 | Player | 退出码 |
| --- | --- | --- | --- | --- |
| NUnit 断言失败 | 1 失败 | 跳过 | 跳过 | 20 |
| 构建预处理主动拒绝 | 3 通过 | 失败 | 跳过 | 20 |
| 修正主相机后重跑 | EditMode 2、PlayMode 1 通过 | Windows IL2CPP 成功 | 第 1 帧场景就绪，第 9 帧截图，正常退出 | 0 |

首次成功路径因样例相机缺少 `MainCamera` 标签而失败。修正后保存、重新打开场景并确认 `Camera.main`。从 Actions 回下载三份阶段报告和 NUnit，核对报告 SHA256、用例名和结果。640×480 PNG 与本机预跑及 Runner 本地原图逐字节一致。

独立 P4 使用仅监听本机的 Unicode 服务和经典工作区。所有版本操作经 P4 Suite 执行。5 个已提交 CL、23 次 CLI 调用覆盖以下读取场景。

- CL 1 建立含两个同名节点的 Prefab 和引用它的 Scene。CL 2 修改第二个节点及场景内独立节点的 `BoxCollider /m_Size/x`，差异和摘要记录 `0.625 → 0.5`。
- CL 3 移动并重命名 Prefab 及其 `.meta`。GUID 不变，影响分析识别未修改的引用场景。按新路径追溯，第二个节点和场景字段定位到 CL 2，第一个节点仍为 `0.75`，定位到 CL 1。作者和时间与提交记录一致。旧节点路径、未序列化字段可区分，查询不存在的 CL 返回 20。
- `repo-check` 在 CL 3 报缺少工程设置和包清单。CL 4 补齐设置、清单和锁文件后，定位到缺失的嵌入包清单。CL 5 补齐后返回 0，比较结果标记问题已解决。资产及其 `.meta` 共四个文件的 SHA256 前后一致，无待提交文件。未覆盖搁置 CL 和生产服务。

已核对 Runner 注销、进程退出、端口释放、工程回收及 Hub、Editor 和 upipe 登记清理。证据在本机独立归档。

### v0.9.3 后台 UI 与视觉断言（2026-12-13）

Windows CLI `v0.9.3-dev.2`（`ac40811`），UPM `0.6.0-2022.57`。本机证据目录 `20261213-150742-upipe-093-ui-proof`。未推送或发布。

- **实机流程**　Unity 2022.3.23f1 Windows x64 IL2CPP 开发包，UGUI 1.0.0、Input System 1.7.0。由 [工作流](WORKFLOWS.md) 在独立桌面启动，两轮各 12 步。点击 Start、输入并回读 `ORBIT 93`、点击 Submit、等待 Launch 切换到 Receipt、验证回显和两次按钮各触发一次。24 张 640×480 PNG 均为 `source=screen`。8 次像素断言逐一对照同帧 PNG。
- **异常分支**　无效坐标在启动前返回 2。第 7 步故意断言错误颜色，返回 20 并归档原帧，后续 Submit 未执行。点击和输入后等待不存在的场景，超时 21，取消 22。核对进程退出、端口释放和运行时描述文件消失。开发包核心文件哈希未变，隔离工程及最近记录已清理。
- **边界**　两条无图形构建环境探针警告，构建错误 0。像素断言只比较指定点的 RGB，坐标来自 PNG 左上角。Go 全量测试、vet 和 Linux amd64、macOS amd64/arm64 交叉构建通过。未执行远端 CI 或其他平台 Unity 验收。

### v0.9.3 本机候选验收（2026-12-13）

Windows CLI `v0.9.3-dev.1`（`4c518f3`），沿用正式 UPM `0.6.0-2022.57`。证据目录 `20261213-144018-upipe-093-proof`，未发布。

- **编译重连**　复现旧域写入成功后紧接的编译请求丢失回执，CLI 返回 11、结果未知，未重发。同步编译现在等同一 Editor 的新域和主线程就绪。两个 Unity 2022.3.23f1 隔离工程同时运行，从 .50 升级的工程连续 5 次严格编译取得不同 Run ID，每次立即读回 188 条命令。另一工程真实 CS1029 返回 20，修复后重载、回读和无修改编译通过。两边状态独立。
- **认证与异常**　传输模拟覆盖 401 后连接信息更新、持续认证失败、403、不同 PID 或工程和禁止重发。v0.9.2 的退出码 12 未在实机重现，根因未定。早期实验中 Unity MovedFromExtractor 异常退出但编译回执显示成功，现以单测验证旧域报告编译失败时返回 20。未重复触发工具崩溃。
- **后台截图**　[工作流](WORKFLOWS.md) 的 `sequence` 步骤可选 `"capture":"screen"`。同一 Windows IL2CPP 开发包两次启动，4 张 640×480 屏幕原帧通过中心和背景像素核对。默认批处理仍可返回 `rerender`。超时 21、取消 22，进程、端口、工程及最近记录已清理。
- **验证范围**　通过本机 Go 全量测试、vet 及 Linux amd64、macOS amd64/arm64 交叉构建。未跑远端 CI 或其他平台 Unity。无图形构建保留环境探针警告。

### v0.9.2 安装与诊断、v0.9.1 独立复测（2026-12-13）

两个候选共用 UPM `0.6.0-2022.57`，本机证据目录为 `20261213-010441-upipe-092-proof`，详见 `acceptance.json` 和 `direct.json`。均未发布。

- **第 2 组独立操作**　用 `15f2c87` 的 CLI 安装随包 Skill。临时会话保留全局工程规则和技能目录，无此前项目历史和测试答案，直接操作指定 CLI。查明嵌套节点、Sprite 名称与 19 位 fileID，无效字段返回 20 后恢复。单次写入将透明度从 0.5 改为 0.625，严格编译通过，重载值和引用一致，双模式 2/2，NUnit 已留档。
- **第 6 组直接截图**　同一 Windows IL2CPP 开发包在普通隐藏窗口中没有产生可读屏幕帧。独立测试探针记录了帧数持续增加和相机回调计数为零。验收程序将原开发包启动到独立的 Windows 桌面，全程不切换用户桌面。会话直接截取 640×480 PNG，`source=screen`，中心和背景像素符合场景。该启动方式属于测试环境，未改变 CLI 的隐藏窗口行为。显式重绘仍标注 `source=rerender`。
- **第 1 组安装与诊断**　`ef1043e` 新增 [doctor 和 Windows 安装指南](WINDOWS-INSTALL.md)。已验证全新工程、空 Skill 目录、从 v0.7.2 的 .50 包升级至 .57、旧包和参考文件差异诊断、备份恢复核对。预检和实际更新均为 11 个 UPM 文件。相同包复装无写入，514 个包文件、工程清单及 Skill 目录均保持原哈希与修改时间。升级后严格编译完成，重载前后均发现 188 条 Editor 命令。本地 Go 全量测试与 vet 通过。
- **后续**　空目录验收使用现有 Windows 系统。干净 Windows、独立 P4、异机报告、真实自托管 Unity Runner 及最终候选同包回归仍待验收。GPU 暂缓。

### v0.9.1 首轮本机验收（2026-12-13）

Windows CLI `v0.9.1-dev.2`（`15f2c87`）与正式版 UPM `0.6.0-2022.57`。证据目录 `20261213-004206-upipe-v091-proof`。本轮尚未发布。

- **接口核对**　用 `schema` 逐一查询 66 个本地入口，共 523 个选项。修复按目录给出的 `schema run -- test --json` 等四种调用。联合目录新增可选 `--inputs`。对照两端原始目录、单条帮助和 Draft 7 规则，Editor 188 条、IL2CPP Player 22 条一致。覆盖单端离线、双端离线和模拟异常目录。
- **AI 操作**　无历史临时会话读取随包 Skill 内容和本次回执，由限定范围的测试程序调用 CLI。发现嵌套节点及 19 位 Sprite fileID，非法字段返回 20 后恢复，一次写入将根透明度从 0.5 改为 0.8125。双模式 2/2，NUnit 已归档。会话发起的普通编译返回 `up_to_date`。测试程序拦截了严格编译，执行方另行验证严格编译、真实脚本重载、保存后回读和嵌套引用。
- **图像与限制**　隐藏窗口两次直接截屏均返回 20，另行验证了 `source=rerender` 和同包启动第 3 帧截图。两张图均为 640×480。直接执行的独立会话受策略限制，另一会话收到历史摘要后退出。仍需在能直接执行 CLI 的无历史会话中完成全流程并核对 `source=screen`。

### v0.8 连续开发与验证

用法、清单和中断恢复见[工作流指南](WORKFLOWS.md)。当前为本地候选，版本以正式发布记录为准。

| 优先顺序 | 交付内容 | 验收标准 |
| --- | --- | --- |
| v0.8.0 | 按 ID 和回执接续编译、构建和测试 | 跨重载查询同一操作，拒绝过期、歧义或无 ID 回执。超时取消只结束等待，写请求不重发。 |
| v0.8.1 | 通用监听和选测 | 脚本与资产连续保存合并，运行中的修改进入下一轮，原过滤器和可选变更选测可用。 |
| v0.8.2 | 自动视觉对照 | 常驻 Editor 打包，使用新包比对多分辨率全图和节点，失败后修复续跑。 |
| v0.8.3 | 单次及监听式工作流 | 串行编译、测试、预览、构建、启动和操作序列。按步骤归档，失败定位并验证中断恢复不重复执行。 |
| v0.8.4 | CLI、Editor、Player 联合发现 | 逐来源核对参数、效果、等待入口、不可用端和随包 Skill。 |
| v0.8.5 | CPU 样本及目标连接 | Editor 与开发 Player 切换，按帧、线程和样本核对子调用、自耗时及占比。 |
| v0.8.6 | IL2CPP 保留配置 | 独立生成与检查 Method Reload 保留配置，用实际开发包核对。 |
| v0.8.7 | URP 14 视觉回归 | 单相机、堆栈、UGUI 全图与节点、动画和重复采样。 |
| v0.9 | 统一候选联测 | 按下方八组清单分列通过、失败和待验收范围，保留候选哈希及证据。 |

### v0.9 · Prefab 节点名称发现（2026-12-12）

本地候选为 Windows CLI `v0.9.0-dev.10`（`3fec07b`）和 UPM `0.6.0-2022.57`。修正仅涉及 Editor 命令与随包 Skill。远端 CI 结果仍属于下方的 `6ebf4ed`。

- **复现**　隔离会话用 dev.9 / .56 的实时命令发现嵌套 Image 和 Sprite。按 19 位 fileID 的十进制字符串读回 Sprite 名称，无效 ID 返回 20，随后读取成功。直接请求 GameObject 自身的 `m_Name` 却要求提供组件。执行方用 Pipeline 只读核对 Prefab 文本后，按实际节点路径写入一次，alpha 从 0.375 改为 0.71875，双模式各通过 1 项。
- **修正**　只在明确读取 `m_Name` 且未指定组件时允许直接读取 GameObject。新装 Skill 说明如何从 Transform 的 `m_Children` 找到子节点，再用 `m_GameObject` 读取名称。复测直接读到根和子节点名称，按完整路径读取同一 Sprite，无需解析 Prefab 文本。
- **验证**　Unity 2022.3.23f1 旧包两项专项测试中 1 项失败，新包 2 项通过。dev.10 的本轮隔离工程 EditMode 与 PlayMode 合计 4/4。整对象读取、其他字段、错误组件和直接写入名称均返回 20，测试前后 Prefab 哈希相同。188 份 Schema 均通过 Draft 7 校验，只有 `get_serialized_fields` 命令描述变化。复装 514 个文件未变，Go 全量测试、vet 和两份 Skill 校验通过。
- **独立性边界**　普通独立会话仍收到历史信息。临时只读会话通过无历史自检，基于 Skill 摘录和本次命令回执分步给出参数，执行方逐项核对后运行。完整自主盲测仍待验证。开发 Player 未在 dev.10 重建。

证据目录 `20261212-231949-upipe-isolated-proof` 保存 `acceptance.json`、原始命令回执、NUnit、候选包和哈希。工程已回收，Hub、Editor 历史、upipe 登记、测试进程和专属监听无残留。当前账户无权查询 Hyper-V，PATH 中未发现 Windows Sandbox 或 p4d。干净 Windows、独立 P4、异机离线报告和真实 Unity Runner 仍需相应环境。最终提交需单独跑三平台 CI 和回装验收。

### v0.9 · 开发分支 CI 和独立 AI 复测（2026-12-12）

[草稿 PR #22](https://github.com/Kayungko/unity-pipe/pull/22) 的 `6ebf4ed` 已通过 [Windows、Ubuntu 和 macOS 原生 CI](https://github.com/Kayungko/unity-pipe/actions/runs/48988796506)。这三项执行 Go 格式、构建、vet 与测试。Unity 部分在本机 Windows x64 隔离工程中使用 2022.3.23f1 验收。以下两版 CLI 共用 UPM `0.6.0-2022.56`。

| 范围 | 验收结果 |
| --- | --- |
| dev.8 · `6ebf4ed` | 复查 `preview-batch` 不兼容参数，退出 2 并提示清单中的 `playerExe`。独立 AI 仅凭新装 Skill 和实时命令查到随机节点和 Sprite，使用负 19 位 fileID 字符串精确读回。非法 ID 返回 20，恢复读取返回 0。首次写入遗漏根节点名，返回 20 后确认原值未变，再用完整路径保存成功。重启 Editor 后回读 alpha 从 0.25 变为 0.6875，嵌套引用一致。EditMode 与 PlayMode 各通过 1 项。会话自动注入过历史摘要，样例答案事先未知。 |
| dev.8 · 本机执行 Windows Runner 脚本 | 测试注入失败返回 20，留存 3 项中 1 项失败的 NUnit，构建及 Player 均跳过。构建预处理注入失败返回 20，保留全部通过的 NUnit 及失败 BuildReport，跳过 Player。移除故障后 3 项通过、IL2CPP 开发包构建成功，场景就绪后第 2 帧截图为 640×480，Player 退出 0。构建有 1 条无图形模式下环境探针警告。三轮报告逐文件核对后留档。 |
| dev.9 · `c6c2b14` | 本地更新两份 Pipeline Skill，补充根节点与子节点的保存目标格式。另一独立会话在新样例上按新装 Skill 只提交 1 次写请求，首次返回 0，alpha 从 0.5625 变为 0.8125。卸载后重载核对无缺失脚本、嵌套引用未变。复装 UPM 514 个文件未变、0 写入，双模式测试共 3 项通过。Skill 校验、Go 全量测试和 vet 通过。此提交尚未经过远端 CI。 |

证据目录 `20261212-230058-upipe-rc-proof` 中的 `acceptance.json` 汇总原始回执和哈希。`final/` 对应 dev.8，`next/` 对应 dev.9。隔离工程已回收，Hub、Editor 最近项目、upipe 登记、测试进程和专属监听均无残留。

**进入 RC 前**，用无历史摘要的独立会话跑完整读写、失败恢复及双模式测试，补干净 Windows、独立 P4、异机报告、真实 Unity Runner 留档。当前仓库可见自托管 Runner 为 0。最终提交还需原生 CI 和候选回装。Mono 开发包模板缺失的限制仍在，GPU 继续暂缓。

### v0.9 · dev.7 跨阶段联测（2026-12-12）

本轮使用 Windows CLI `v0.9.0-dev.7`（`a78fefd`）和 UPM `0.6.0-2022.56`。两个隔离工程均为 Unity 2022.3.23f1，联测前后按原清单核对两份 SHA256。当前仍为本地候选。

| 验收组 | 实测结果与边界 |
| --- | --- |
| 1 安装 | A 首装 514 个文件，B 从 .50 升级更新 8 个文件。复装两端均 514 个文件未变、0 写入。新用户目录安装并重装的 Skill 与仓库哈希一致。本机已有开发工具。 |
| 2 AI | 联合目录列出 CLI 66、Editor 188、Player 22 条。独立 AI 用随包 Skill 和实时发现读取嵌套 Badge 的 Sprite，按十进制字符串传入 19 位 fileID，读回 BadgeIcon。非法引用返回 20 后恢复。专用命令写入 Card 的 alpha，重载后由 1 变为 0.625，双模式各通过 1 项。会话自动收到历史摘要，严格盲测仍待验证。 |
| 3 编译、测试与构建 | 三轮监听各快速保存三次，依次返回 0、20、0。EditMode 失败后 PlayMode 继续，修复后仅重跑 1 项，零匹配要求命中时返回 20。暂停构建消费后，等待超时 21、取消 22、域重载中断 20 均对应原 ID，预处理计数为 0。IL2CPP 注入失败和移除故障后成功分别对应新 ID，各进入预处理 1 次。Mono 恢复构建缺少本机开发包模板 WindowsPlayer.exe，未通过。 |
| 4 资产 | 跨工程导入保留嵌套 Prefab、GUID 和子资产引用。同路径不同 GUID 与同 GUID 不同路径均返回 20，拒绝前后分别核对 545、551 个文件未变。非法字段写入未改变 Prefab。Git 差异、摘要和归因核对 0.625 → 0.5，恢复后两工程 Card 和 meta 哈希一致。 |
| 5 视觉 | Built-in 9 项、URP 14.0.10 单相机和堆栈各 6 项通过既有基线。预览进程全部正常退出。ZIP 在本机含中文和空格的路径解压，验证 255 个链接及 103 张 PNG。 |
| 6 Player | Windows IL2CPP 开发包两次复跑均退出 0，启动帧相同，621 个文件哈希不变。查询、点击、等待和断言四步通过。 |
| 7 性能 | 同一 Player 开关样例卡顿各采 40 帧，比较第 2–36 帧。定位 UpTrial.Spike 和 UpTrial.Update 分配栈。CPU P95 从 21.27 降到 17.13 ms，GC 分配中位数从 65,568 B 降到 0 B。复测仍有 25/35 帧超过 16.67 ms，总分配 488 B。快照 9,117,620 字节。 |
| 8 CI 与发布 | 候选的本机 Go 测试、vet 与交叉编译见下方记录。三平台原生 CI、真实 Windows Unity Runner 成功与失败留档及发布校验未执行。 |

证据保存在 `20261212-223510-upipe-gate7`，包括 `acceptance.json`、`independent/`、`asset-history/` 两次测试提交、NUnit、构建日志、性能采集及 `unity-pipe-dev7-visual.zip`。两个工程已回收，Hub、Editor 最近项目、upipe 登记及专属进程和监听均无残留。

**联测后的单独修正**

`42de174` 改进 `preview-batch` 的参数错误提示。使用清单中的 `playerExe` 选择目标，传入项目路径、Player 路径、负超时或额外位置参数时分别给出原因。Go 全量测试和 vet 通过，独立构建的 CLI 实测误传项目路径返回退出码 2 和原有 JSON 错误结构。锁定的 dev.7 未包含该修正。

**下一步**

先在无历史摘要的独立会话复核 AI 路径，再补干净 Windows、隔离 P4、异机离线报告及真实 Runner 证据。进入 RC 前按最终提交重建、回装和验证，区分已验收的 Windows IL2CPP 与尚未通过的 Mono，GPU 继续暂缓。

### v0.9 · ObjectRef 参数发现与回读（2026-12-12）

当时的本地候选为 Windows CLI `v0.9.0-dev.7`（`a78fefd`）和 UPM `0.6.0-2022.56`。本轮针对第 2 组 AI 接口做专项回归。下方 dev.6 / .55 的记录单独保留。

| 范围 | 实测结果 |
| --- | --- |
| 参数发现 | `ObjectRef` 描述字符串句柄、整数实例 ID 和结构化引用。可选参数允许空值。Pipeline Skill 同步说明大整数可按十进制字符串传入。PowerShell 默认解析通过，`commands --full` 和联合目录保留字符串形式的 schema，`help --inputs` 提供等价对象。 |
| Editor | Unity 2022.3.23f1 的 188 条内置命令中，46 条直接参数和 `set_graphics_settings` 的嵌套字段更新，141 条 Schema 未变。加上 1 条隔离测试命令，189 份 Schema 均通过 Draft 7 检查。旧包 7 项测试中新增的 2 项失败，新包 7 项全部通过。 |
| 实际引用 | 18 次读取覆盖 Prefab、场景节点和 Sprite 子资产，含 18 位 fileID。9 个非法或缺参请求均返回 20，复查嵌套 Prefab 无缺失引用。`set_parent` 传 null、空串或省略 parent 均解除父子关系。 |
| Windows IL2CPP | 由 dev.6 向安装 .56 的 Editor 发起构建，0 错误，1 条无图形模式下环境探针更新警告。dev.7 发现 23 条 Player 命令，其中隔离命令 `qa_ref_gate` 回读路径、整数、instanceID 别名和 GUID 加长 fileID，非法布尔值返回 20。该命令验证参数绑定，子资产解析在 Editor 验收。 |
| 交付检查 | dev.7 复装 .56，514 个文件未变、0 写入。新用户目录安装的 Skill 与两处源码哈希一致。Go 全量测试、vet 和 Linux x64、macOS x64 / arm64 交叉编译通过。 |

证据目录 `20261212-221552-upipe-refs` 含 `acceptance.json`、NUnit、测试代码、构建回执、候选包及 SHA256。隔离工程已回收，Hub、最近项目、upipe 登记和专属进程、端口均无残留。

跨阶段联测与独立 AI 执行结果见上方 dev.7 记录。干净 Windows、独立 P4、异机报告及三平台原生 CI 仍待验证。本次仓库查询可见的自托管 Runner 数量为 0，真实 Unity Runner 的成功和失败归档待具备相应环境后验收。GPU 继续暂缓。

### v0.9 同一候选组合回归（2026-12-12）

Windows CLI `v0.9.0-dev.6`（`0a920d0`）和 UPM `0.6.0-2022.55` 在两套新隔离工程中完成本机联测。测试前后均按原清单核对 SHA256。以下编号对应 v1.0 验收清单。第 6 组的异常输入与断连另见下方同一候选的运行时记录。

| 组 | 本轮结果 | 待验或限制 |
| --- | --- | --- |
| 1 安装 | A 首装，B 从正式版 .50 升级，更新 6 个文件。两端复装均为 514 个文件未变、0 写入。新用户目录安装和复装的 Skill 哈希与仓库一致。 | 本机有既有工具链，仍需干净 Windows。 |
| 2 AI | 独立 AI 在 B 发现 188 条命令，读到 alpha 0.625 和嵌套 Image 的 BadgeIcon 引用。双模式各通过 1 项，零匹配返回 20 后可立即读取。A 联合目录列出 CLI 66、Editor 196、Player 23 条，后两者分别含 8 条和 1 条辅助命令。 | `get_serialized_fields.target` 参数标为 ObjectRef，生成的 JSON Schema 只列 string，实际接受对象。该差异已在上方 .56 专项回归中修正。 |
| 3 编译、测试与构建 | 三轮监听各连续保存三次，退出码为 0、20、0。编译错误恢复、双模式失败续跑、按 Run ID 仅重跑失败项及 NUnit 已核对。暂停消费后等待超时 21、取消 22、域重载中断 20 对应同一构建 ID，实际启动 0 次。注入预处理异常的构建失败，新 ID 恢复成功。再加三个预览构建，五次各执行一次。 | 零匹配时 NUnit 可能标为 Passed，要求有匹配时检查 `--require-match`、退出码和总数。 |
| 4 资产 | 嵌套 Prefab 跨工程导入，GUID、64 位 fileID 与引用一致。缺依赖、路径冲突、GUID 冲突和非法写入均返回 20，目标内容哈希不变。Git 差异、摘要和字段追溯均核对 0.625 → 0.5。 | 独立 P4 待验。添加 UGUI、URP 时重载断连均返回 11，核对清单和可用命令后继续，未重发。 |
| 5 视觉 | Built-in 9 项、URP 14.0.10 单相机和堆栈各 6 项通过既有基线。动画首尾不同、回到起点一致。报告移至含空格及中文的目录、打包再解压，255 个报告链接与 PNG 可读。 | 离线 ZIP 在同一台机器核对，仍需异机打开。 |
| 6 Player | Windows IL2CPP 开发包连续启动两次，退出 0。启动帧 PNG 相同，621 个文件哈希未变。真实查询、点击、等待、状态断言通过。 | 本次覆盖 Windows 开发包。 |
| 7 性能 | 同一 Player 各采 40 帧，对比第 2–36 帧。定位到 UpTrial.Spike 和分配调用栈。关闭样例暂停及分配后，CPU P95 从 21.18 降至 17.01 ms，GC 中位数从 65,568 降至 0 B。已核对 Editor 与 Player 切换，留存 8,915,047 字节快照。 | 超过 16.67 ms 的帧从 35 降至 19。复测总分配仍有 584 B，未稳定达到 60 FPS。GPU 暂缓。 |
| 8 CI 与发布 | 沿用同一代码提交的本地 Go 测试、vet 和交叉编译记录。 | 三平台原生 CI、获授权的 Windows Unity Runner 成功与失败归档及发布校验均待执行。 |

本轮证据目录 `20261212-214130-upipe-unified6` 保存 `acceptance.json`、`independent/acceptance.json`、原始回执、截图、Profiler 采集及 `unity-pipe-dev6-visual.zip`。两个工程已回收，Hub、Editor 历史、upipe 登记及专属进程均无残留。仍为本地候选。

### v0.9 运行时失败与 Skill 复测（2026-12-12）

该轮本地候选为 Windows CLI `v0.9.0-dev.6`（`0a920d0`）和 UPM `0.6.0-2022.55`。UPM 沿用锁定包。Skill 由 CLI 内嵌，UPM 构建会排除 `.claude`。本轮证据目录为 `20261212-211010-upipe-runtime-skill`，汇总在 `acceptance.json`，候选和哈希在 `final/`。

| 范围 | 实测结果 |
| --- | --- |
| 新安装 Skill | `2163db6` 同步了两处指引。独立 AI 在 dev.5 的全新安装目录读取 Skill，第一轮误等 ready，恢复后改查 playing，第二轮完成 Mono 热更和回滚，23 → 43 → 23。dev.6 重装后 Skill 哈希与盲测版一致。另用 dev.6 实测 Editor Mono 与解释器，未变、更改、拒绝签名变化、回滚依次读到 23、43、43、23，设置已恢复。 |
| Windows Player 启动 | dev.4 复现同目录第二个进程退出后原 Player 的连接文件消失，原进程按 PID 和启动时间定向回收。dev.6 在同一 Windows 会话内按产物目录协调启动，检测到活动 Player 时，工作流序列与 player-run 均返回 13。原连接未变，四步操作通过。退出后可再次启动，681 个文件哈希不变。 |
| 工作流与运行时序列 | 工作流第 2 步断言失败返回 20，保存失败截图。缺少可恢复的成功回执时，恢复返回 30 并拒绝重放。成功的工作流可跳过已完成步骤。另测点击后第 3 步等待超时 21、取消 22、断连 11，均报告已完成 2 步且不可自动重试，各自只触发 1 次点击。 |
| URP 14.0.10 | Unity 2022.3.23f1 Windows IL2CPP 开发包，dev.4 和 dev.6 分别复跑。隐藏原屏空帧返回 20。显式重渲染时，单相机、Base/Overlay 堆栈、关闭 UI 三组各两张截图一致。额外 Base、孤立 Overlay 返回 20，退出时相机和 UI 状态已恢复。单相机和堆栈均完成 10 步交互。 |
| 工程与工具 | Go 全量测试、vet、Linux amd64 和 macOS 双架构交叉编译通过。两工程回装各 514 个文件，写入 0。隔离工程已回收，Hub、Editor 最近项目、upipe 登记及专属进程均无残留。 |

跨阶段复测结果见上方同一候选组合记录。独立 P4 还需可用的隔离服务与测试工作区。干净 Windows、异机报告、三平台原生 CI 和授权 Unity Runner 分开验收。GPU 暂缓，尚未进入 RC。

### v0.9 锁定候选复测（2026-12-12）

沿用下方 `b118191` 的 Windows CLI `v0.9.0-dev.4` 和 UPM `0.6.0-2022.55`，复核两个 SHA256 一致。以下结果补充第四至八轮记录，证据在 `20261212-203138-upipe-fixed55/acceptance.json` 和同目录原始文件。

| 验收组 | 本轮结果 |
| --- | --- |
| 1 安装 | 新工程 A 首装。工程 B 先运行正式版 .50，再升级到 .55，6 个文件更新，508 个未变。两端关闭后复装均为 514 个文件未变，写入 0。使用已有 Windows 环境。 |
| 3 编译、测试和构建 | 注入编译错误后重编译与就绪检查均返回 20，修复后双模式通过。另测 EditMode 失败后 PlayMode 继续通过，按 Run ID 仅重跑失败用例，修复后通过。五份 NUnit 与结果一致。IL2CPP 开发构建由预处理钩子抛出 BuildFailedException，等待原 ID 返回 20。移除故障后显式提交新 ID 成功，两个 ID 各执行一次。新包首帧进入 Gate 场景，截图和日志留档，退出 0，961 个文件哈希不变。 |
| 4 资产与 Git | 缺 UGUI、同路径异 GUID、同 GUID 异路径、非法字段输入均返回 20，Assets、Packages 和 ProjectSettings 哈希不变。添加 UGUI 时断连返回 11，核对清单后继续，未重发。嵌套引用及 64 位 fileID 一致，重载后 alpha 为 0.625。Git 差异、摘要及追溯均指向同一次 0.625 → 0.5 的变更。 |
| 6 热更 | 无配置和显式禁用驱动时，Mono 更改未生效。启用驱动后分别打开和关闭自动启动，Editor Mono 和解释器四组均读回 23 → 43 → 43 → 23。详见[热更前置检查](WORKFLOWS.md#editor-play-mode-方法热更)。已恢复临时设置。 |

两工程及测试版本库已回收，专属进程、监听端口和工程登记无残留。dev.4 的随包 Skill 缺少热更前置检查，后续更改和复测见上方记录。其余待验项包括干净 Windows、独立 P4、异机离线报告、运行时失败分支和获授权的原生 CI / Unity Runner。未进入 RC。

### v0.9 第四至八轮本地结果（2026-12-12）

在两个隔离的 Unity 2022.3.23f1 工程中先跑 dev.3 / .54，修复后用 `b118191` 的 Windows CLI `v0.9.0-dev.4` 和 UPM `0.6.0-2022.55` 复测。以下按 v1.0 验收组编号记录。尚未在同一对包上完成八组验收。

- 构建处理器优先读取本次 BuildReport 的 Development 标志。开发构建误报已消失。反向用例将全局设置打开，非开发构建仍触发警告，测试钩子在打包前主动终止。相关 Editor 测试通过 3 项。
- 域重载期间观察到一次无结构化错误数据的 HTTP 400。`wait ready` 只在连接阶段为此额外探测一次状态。连续失败、认证错误、结构化错误和主线程命令失败按原契约返回，写操作不重发。重试边界由 Go 测试覆盖。
- 两份随包 Skill 已同步说明构建预检、零匹配、嵌套结果和 Method Reload 的判定方法。

| 组 | 本轮验证结果 | 后续验收 |
| --- | --- | --- |
| 1 | 两个工程回装 .55 各核对 514 个文件，写入 0。 | 干净 Windows 首装及正式版直升最终包。 |
| 2 | 独立 AI 只用新版 Skill 和 CLI，发现 188 条 Editor 命令。普通和全量编译、双模式测试通过。零匹配及缺失场景均返回 20，预检前后构建状态保持 idle。 | 在干净系统复核首次安装后的发现。 |
| 3 | dev.4 监听三轮，每轮连续保存三次，只触发一次，退出码依次为 0、20、0。Built-in、URP 开发包与三个预览包均构建成功，每个 ID 各执行一次。暂停队列后等待超时 21、取消 22、域重载中断 20 均对应同一 ID，实际构建次数为 0。Built-in 连续启动两次退出 0，截图和日志齐全，682 个文件哈希未变。 | 队列中断与构建中断分开记录。dev.3 的双模式失败续跑、只重跑失败项、修复后 NUnit 通过，以及前轮真实构建失败需在最终包复验。 |
| 4 | dev.3 双工程导入后嵌套 Prefab 的 Sprite 引用保持 GUID 和 64 位 fileID，缺失 0。字段保存重载为 0.625。缺依赖、路径或 GUID 冲突及非法输入均返回 20，前后资产、包和设置哈希一致。Git 差异、摘要与字段追溯已跑。 | 最终包重复双工程和 Git 用例。真实 P4 需独立环境。 |
| 5 | dev.4 对照 dev.3 基线，Built-in 9 项、URP 14.0.10 单相机和堆栈各 6 项通过。各组动画首尾不同，回到起点图像一致。复制三份 HTML 报告后，本机检查 255 处本地链接均有效。 | 异机离线打开报告。 |
| 6 | dev.4 在 URP Player 完成 10 步交互和工作流恢复。dev.3 另测失败截图、重渲染、额外 Base 和孤立 Overlay 拒绝。Editor Mono、解释器及 IL2CPP 的 partial 方法回读依次为 23、43、43、23，覆盖未变、更改、拒绝签名变化及回滚。dev.4 重跑了 IL2CPP。 | 保留原屏与重渲染的来源区别。最终包补 Editor 热更及运行时失败路径。 |
| 7 | dev.4 同一 IL2CPP Player 前后各采 40 帧，比较第 2–36 帧。定位到 `UpTrial.Spike` 和 GC 分配栈。关闭样例暂停与分配后，CPU P95 从 21.09 降到 17.00 ms，GC 中位数从 65,568 降到 0 B。超过 16.67 ms 的帧从 35 降到 22。已切回 Editor 并保存 12,036,744 字节的 Player 快照。 | 复测窗口仍有 584 B 分配，未达到稳定 60 FPS。GPU 暂缓。 |
| 8 | 本地 Go 全量测试、vet 和 Linux amd64、macOS amd64 / arm64 交叉编译通过。两个工程已回收，Hub、Editor 历史和 upipe 登记均无残留。 | 三平台原生 CI、授权 Unity Runner 成功与失败归档、发布及回下载校验待执行。 |

验收证据目录名为 `20261212-195053-upipe-gate48`，含 `acceptance.json`、原始报告、样例与回收凭据。复测时先核对 `candidate/SHA256SUMS.txt`。

| 本地候选 | SHA256 |
| --- | --- |
| Windows upipe.exe | `6C389257BCB9104CEEF2120390FAD3BDB6B005510590212EEA50CFA69D3CE95B` |
| com.unity.pipeline-0.6.0-2022.55.tgz | `F1C74F6A9AEF334BCEA8E3AA9F044D01EDC7793E2F98A69AD1007541FEAA9619` |

### v0.9 第四至八轮执行顺序

以 `v0.9.0-dev.3`（`41b13f8`）和 UPM `0.6.0-2022.54` 为起点。逐轮记录实测、失败及环境缺口。若替换候选，重算哈希并复跑受影响用例。

| 轮次 | 验收目标 |
| --- | --- |
| 4 | Windows x64 IL2CPP 真构建、启动与复跑。核对提交次数、构建 ID、报错与中断、截图、日志、文件哈希及进程回收。 |
| 5 | Built-in 和 URP 14 的 UI 预览与交互。区分原屏与重渲染，验证失败现场、断点恢复和可移植报告。 |
| 6 | 同场景定位并移除 20 ms 暂停与约 64 KB 分配。各采 40 帧，对照第 2–36 帧的 CPU P95、GC 和异常帧，单列内存快照及目标切换。 |
| 7 | 双工程导入、字段保存与回滚，监听、双模式测试、失败重跑、NUnit、版本库及 Method Reload 回归。 |
| 8 | 独立 AI 只用随包 Skill 和动态发现完成任务，修订有实证的说明缺口。 |

本地结果按下方 v1.0 八组清单汇总。干净 Windows、真实 P4、授权 Runner 和三平台 CI 分开验收。RC 及发布需另行授权，GPU 继续暂缓。

### v0.9 第三轮联测记录（2026-12-12）

本地 Windows CLI 候选更新到 `v0.9.0-dev.3`（`41b13f8`），UPM 仍为 `0.6.0-2022.54`。本轮覆盖第 1、3 组的一部分，未发布。

- **升级**　核对正式 v0.7.2 和候选包哈希。在隔离工程目录先用正式 CLI 安装 .50，再用 dev.2 预检并升级 .54。514 个文件与包内容逐一比对，预检无改动，升级只写 5 个文件，其他 509 个哈希和修改时间均未变。Unity 2022.3.23f1 打开并关闭后用 dev.3 复装，514 个一致、0 写入。干净系统安装与旧版已导入工程的升级仍需另测。
- **构建中断与真实失败**　Built-in 工程通过 Editor 测试脚本暂时移除队列消费回调，使用真实 `build --no-wait` 提交。先验收超时 21、取消 22 及排队状态，再请求主 Editor 域重载。按原 ID 收到 `interrupted` 和 20，构建预处理回调计数为 0。恢复后用预处理回调抛出 `BuildFailedException`，回调只执行 1 次，返回 `Failed` 和 20。dev.2、dev.3 各跑一轮。
- **矛盾报告**　附加流式场景构建触发 Unity 断言，报告同时包含 `Succeeded`、`totalErrors=1` 和详细错误。dev.2 误报成功，dev.3 按 ID 和回执重查同一报告均返回 20，保留全部原始字段。工作流重新触发后停在构建步骤，恢复时沿用原回执，不重复构建，也未进入下一步。仅含警告的兼容性由 Go 测试覆盖。
- **成功路径限制**　本机 Mono 模板缺少 `WindowsPlayer.exe`，未生成可运行的 Player。dev.3 离线回放上轮 IL2CPP 成功报告和本轮矛盾报告分别返回 0、20。仍需在有足够空间的隔离工程中用 dev.3 与 .54 实际重建 Windows IL2CPP 开发包，完成成功路径、启动、截图和性能对照，再按八组清单收口。

### v0.9 第二轮联测记录（2026-12-12）

Windows CLI `v0.9.0-dev.2` 与 UPM `0.6.0-2022.54` 来自 `02ef7ce`。本轮使用两个隔离的 Unity 2022.3.23f1 工程，补测以下项目。首轮第 6 组的隐藏 URP Player 截图问题已在限定场景下解决。

| 组 | 实测结果 |
| --- | --- |
| 1 · 安装 | 两个工程关闭后复装，分别有 514 个文件一致、0 写入。新装 Skill 与仓库文件哈希一致。 |
| 3 · 编译和测试 | 按回执接续编译失败与恢复。EditMode 故意失败后 PlayMode 仍执行，按同一 Run ID 合并，NUnit 记录 1 败 1 过，退出 20。修复后 2 项均过。 |
| 4 · 跨工程资产 | 嵌套 Prefab 与 Sprite 导入后核对 GUID、子资产 fileID、按钮引用及 Missing Script。缺 UGUI、路径冲突、GUID 移位及非法字段输入均退出 20，拒绝前后 Assets、Packages、ProjectSettings 文件哈希清单一致。合法字段值 0.625 重载后保留。 |
| 6 · 运行时自动化 | URP 14.0.10 Windows IL2CPP 开发包，隐藏窗口下验证单 Base、Base/Overlay 堆栈、有无 Overlay UI。连续截图像素一致，点击后按钮变色。查询、点击、等待和断言各有截图，续跑后共点击 1 次。故意失败定位到第 1 步。第二个 Base 或未入栈的 Overlay 均拒绝。另在 Editor 单独运行 4 项相机选择测试，全部通过。 |

独立截图矩阵使用首轮 CLI 配合新包，工作流及恢复用 dev.2。截图来源 `rerender` 表示重渲染，不能用作屏幕原帧证据。下一步锁定同一对候选包，按八组清单复跑，重点补齐构建中断、Built-in 与 URP、性能对照和版本库回归。独立 AI 盲测、干净 Windows 首装与正式版升级、真实 P4 数据、自托管 Unity Runner 和三平台 CI 仍待验收。本轮未发布，GPU 继续暂缓。

### v0.9 首轮联测记录（2026-12-12）

本地 Windows CLI `v0.9.0-dev` 基于 `fa37362`，配套 UPM `0.6.0-2022.53`。v0.8.0 至 v0.8.7 的开发验证和最终候选复测分开记录。以下编号对应下方八组验收。仍需在锁定后的同一对包上跑完全部清单。

| 组 | 本轮证据 | 剩余验收 |
| --- | --- | --- |
| 1 | Unity 2022.3.23f1 会给 136 份脚本和 1 份 DLL 的精简元数据补全默认导入器。修正识别后复装 514 个文件，0 写入，安装的 Skill 与源码哈希相同。 | 干净 Windows 首装、从正式旧版升级 |
| 2 | 本地目录、Editor 和开发 Player 联合发现，缺端单独报告。 | 新 AI 会话盲测 |
| 3 | 编译错误修复后监听续跑，Git 快照只选中 WatchTests。构建等待超时 21、取消 22 后按原 ID 取回成功结果。最终候选复跑编译、测试、NUnit、操作序列及恢复。 | 固定候选再跑跨重载双模式与构建中断全矩阵 |
| 4 | 本轮只覆盖 Git 快照选测及隔离 Prefab 保存重载。 | 双工程导入、引用恢复、非法输入回滚与 Git / P4 全回归 |
| 5 | 最终 CLI 复跑 Built-in 和 URP 14.0.10 预览。URP 单相机和堆栈各 6 例，9 张截图对照一致，含遮罩节点、动画重复采样和材质替换。 | 使用最终包重建 Built-in 专用 Player，异机打开离线报告 |
| 6 | Built-in IL2CPP 开发包，Both 后端和 Input System 虚拟鼠标。按钮真实回调 1 次，等待、断言、失败定位、重渲染截图和日志已核对。 | 隐藏 URP Player 空屏时不能使用 Built-in 重渲染回退。专用 URP 预览与运行时截图分别验收。 |
| 7 | 开发包采集前后各 40 帧，比较第 2–36 帧。样例关闭 20 ms 暂停与分配后，CPU P95 从 21.11 降到 17.04 ms，GC 中位数从 65,568 降到 0 B。另核对直接子调用和分配调用栈。 | 用锁定候选重复同窗采集。17.04 ms 仍高于 60 FPS 帧预算。GPU 暂缓。 |
| 8 | 本地 Go 测试、vet、Linux amd64 和 macOS amd64 / arm64 交叉编译。 | 三平台 CI、授权的 Unity Runner 成功与失败归档、发布后回下载 |

### v0.5 至 v0.7 交付记录

小版本顺序可随实测调整。优先级和完成条件如下。

| 顺序 | 内容 | 验收标准 |
| --- | --- | --- |
| v0.5.0 | Input System 可选依赖和真实输入 | Legacy 无依赖可编译，输入不可用时明确失败。新输入和 Both 在 Play Mode 和 Windows IL2CPP 开发 Player 验证键盘、鼠标、UGUI 回调、禁用和遮挡。记录未覆盖组合。禁止直接调用按钮事件替代输入。 |
| v0.5.1 | 运行时节点查询 `runtime_query` | Play Mode 和 IL2CPP 开发 Player 读取同路径节点、附加场景、常驻节点、隐藏层级和 UGUI / TMP 文本。用 v0.5.0 点击后按原实例 ID 回读状态，验收零匹配、分页和非法参数。 |
| v0.5.2 | 按节点交互 `runtime_interact` | 在 Play Mode 和 IL2CPP 开发包验证 Overlay、Camera 和嵌套 Canvas 下 Button、Toggle、Slider、InputField 的实际回调与独立状态回读。遮挡、禁用、不可交互、同名歧义时不发送输入。输入后验证失败须保留实际状态。 |
| v0.5.3 | 条件等待 `upipe wait runtime` | 在 Play Mode 与 Windows IL2CPP 开发 Player 验收节点出现、消失、激活、文本、Toggle、Slider、可交互状态和活动场景切换。核对超时 21、取消 22、断连 11、最后观测和单信封 JSON。 |
| v0.5.4 | 操作序列 `upipe sequence` | 在 Play Mode 与 IL2CPP 开发包复跑查询、点击、输入、等待和断言。检查失败步骤编号、已完成结果、超时、取消及断连。用实际回调次数确认已发送输入没有自动重发，丢失回包时标明结果未知。 |
| v0.5.5 | 运行报告 `sequence --report-dir` | 在 Editor Play Mode 和 Windows IL2CPP 开发包归档每步结果、截图和本轮日志。复制目录后离线复核失败步骤、实际 UI 变化及图片来源，验收超时、取消、断连和缺图时保留原始操作结果。 |
| v0.6.0 | 内置命令效果与 `commands --effect` | 分别导出 Editor 和 Windows IL2CPP 开发 Player 的目录。按命令核对声明，四种筛选互斥且并集覆盖完整目录。核对分组、精确帮助、未声明的项目命令、旧包拒绝静默忽略筛选，以及 v0.5.5 命令名和参数兼容。 |
| v0.6.1 | 参数发现与输入提示，`help <name> --inputs` | 在隔离工程的 Editor 和 Windows IL2CPP 开发 Player 对照必填项、默认值、字符串选项、嵌套枚举及 Flags 与实际绑定。Editor 核对序列化字段索引、显式底层值和无效输入后回读，回归旧版帮助及单信封输出。 |
| v0.6.2 | 结构化失败与修复指引，`error.guidance` | 在 Editor 和 Windows IL2CPP 开发 Player 核对参数错误、命令拒绝、功能不可用、执行失败和异步任务。写入后丢失回包时只执行一次，检查未知结果及状态回读。用旧客户端回归单信封 JSON、原始诊断和退出码。 |
| v0.6 阶段验收 | [v0.6.2 已发布](https://github.com/Kayungko/unity-pipe/releases/tag/v0.6.2)，包含 v0.5.0 至 v0.6.2 | 独立 CLI 进程用新装 Skill 和实时目录完成两端发现、交互及失败定位。独立 AI 会话盲测待验证。 |
| v0.7.0 | 同一批次复用预览 Player | opt-in `preview-batch --reuse-player`。同路径资产 A→B→A，核对 PID 一致、截图变化与复原、资源卸载、源文件哈希。覆盖坏包后续跑、超时、取消、进程回收和旧入口。 |
| v0.7.1 | Prefab 动画定时采样 | 单次和批次指定片段名与秒数，比较首帧、中间帧、末帧与重复采样。验证同名歧义、越界、缺失片段后的续跑、旧入口、源文件哈希与进程回收。 |
| v0.7.2 | 多分辨率 UI 对照 | 同一 Prefab 按分辨率展开，单次渲染保存全图和指定 RectTransform 节点截图。独立比较两类基线。验证 Overlay、Camera Canvas、嵌套遮罩、布局适配、异常续跑、源文件哈希与进程回收。 |

并行候选为 CPU 样本子调用与耗时占比、独立 Profiler 目标连接，以及 Method Reload 在 IL2CPP 下的保留配置。多人编排、Unity 6 原生 Build Profile、云端 Project Service 和 Hub 许可证管理不列入 v1.0 必须项。

### v1.0 正式版回装检查

- 冻结功能。以 v1.0.0-rc.1 为基线，正式版候选包含 UPM `0.6.0-2022.58` 的严格编译修复。升级 CLI 后仍需更新工程内的包，旧版 Editor 包按原行为运行。
- 在未聚焦的隔离 Editor 新建含未定义符号的脚本，不预先刷新，直接运行 `recompile --strict`。要求首次返回 20 且诊断包含新文件，修复后返回 0，紧接的 `commands` 成功。
- 在程序集 A 留一条警告，普通编译后仅修改程序集 B，再执行严格编译。要求仍能报告 A 的警告。无文件改动时复查也应返回 20，消除警告后恢复 0。
- 复核双模式测试与 NUnit，验收测试失败、构建失败和 Windows IL2CPP 成功启动截图。发布前区分本机结果和同一提交的三平台 CI。新会话若收到全局操作提示，单列上下文来源。

### v1.0 验收清单（RC 前记录）

| 组 | v0.9.0 正式包已复测 | 进入 RC 前仍需验证 |
| --- | --- | --- |
| 1 | 本机全新工程、从 .50 升级、复装 514 文件未改 | 隔离目录安装、Skill 升级与复装，干净 Windows 可选 |
| 2 | 两工程各发现 188 条 Editor 命令 | 三端参数一致性、无历史独立 AI 全流程 |
| 3 | 8 次编译、两次失败后恢复、双模式 6/6、NUnit、构建 | 候选的超时取消、跨重载与重复提交检查 |
| 4 | 正式版未重跑跨工程导入 | 复测 beta 的嵌套 Prefab、非法输入回滚、Git 和独立 P4 |
| 5 | 启动截图 | Built-in / URP 14 视觉回归、异机报告 |
| 6 | IL2CPP 开发包启动与退出 | 输入、等待、断言和失败归档 |
| 7 | 仅构建 IL2CPP 样例 | 固定帧窗口复测 CPU 和 GC |
| 8 | 三平台 CLI CI、本地 Windows 脚本、11 个附件 | 真实自托管 Unity Runner 成功和失败分支 |

1. 在本机 Windows 隔离目录 首次安装并从旧版升级，复装不改相同文件，检查 CLI、UPM、Skill 的版本和 SHA256。
2. 新 AI 会话仅凭随包 Skill 和动态目录选择实例、发现命令并处理失败。每次新增入口同步 Skill、帮助和示例。
3. 冷启动、编译失败恢复、跨域重载、EditMode 与 PlayMode 连跑、NUnit 和构建回传均通过。核对单信封 JSON、退出码、操作 ID、提交次数和超时取消。
4. 跨工程导入嵌套 Prefab，修改保存并重载，核对 GUID、引用及非法输入回滚，回归既有 Git / P4 读取流程。
5. Built-in 与 URP 14 分别验证 UGUI 多分辨率预览、基线对照和可移植离线报告。
6. 在 Windows 开发 Player 中执行真实输入、条件等待和断言。核对交互结果、失败截图、日志及进程退出。
7. 用同一场景复现 IL2CPP 卡顿，定位 CPU 热点和 GC 分配，修复后按相同帧窗口比较，区分零值与缺测。
8. 通过三平台 CLI CI，在有 Unity 授权的 Windows 自托管 Runner 上执行测试、构建、启动和归档，验证失败分支。获准发布后回下载全部附件核对 SHA256。

### v0.3 开发记录

| 版本 | 状态 | 已完成的能力 |
| --- | --- | --- |
| v0.2.4 | 已发布，提交 `ae620d9`。 | 包含构建后启动、UGUI 局部裁切、离线报告及启动场景和帧数等待。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.2.4) |
| v0.2.9 | 已发布，提交 `571f594`，包含 v0.2.5 至 v0.2.8。 | CLI JSON 命令清单、随 CLI 分发的 Pipeline Skill、常驻 Editor 启动与复用、按 Run ID 查询和取消测试、NUnit 导出及独立编译。三平台 CI 通过，11 个附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.2.9) |
| v0.3.1 | 已发布，提交 `8449715`，包含 v0.3.0。 | 离线检查和导出 `.unitypackage`，在目标工程预检双向 GUID 冲突和 UPM 依赖，通过后导入并回读 GUID。三平台 CI 通过，11 个附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.3.1) |
| v0.3.2 | 已发布，提交 `885d00a`。 | 保存的 Prefab 变更可用本地预览 Player 对照，HTML 离线报告随附实际用于比较的基线。三平台 CI 通过，11 个附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.3.2) |

1. **查看和导出资产包**。用隔离 Unity 2022.3.23f1 的嵌套 UGUI Prefab 导出，核对 GUID、跨目录 Sprite、依赖开关、同名文件保护以及关闭 Editor 后的检查。损坏包须返回结构化失败。
2. **导入预检和导入**。在另一隔离工程识别同路径不同 GUID、同 GUID 不同路径和 `Packages/` 依赖。核对导入后快照、GUID 及引用，验收拒绝时项目无变更。
3. **资产到视觉报告**。在目标隔离工程修改导入的 Prefab，保存并重载后使用本地预览 Player 生成前后截图和可迁移的离线报告。核对嵌套引用、基线哈希、像素变化、报告移动后的链接以及通过和超阈值两种退出码。

### v0.4 性能诊断首轮验收

以已发布的 CLI v0.3.2 和 UPM `0.6.0-2022.37` 为基线，在隔离 Unity 2022.3.23f1 Windows x64 IL2CPP Development Player 上完成采集、慢帧排序、帧内调用链和 GC 分配诊断。用同一份场景的两次构建复测，每轮取 120 个连续有效帧。模拟列表把每行重算公共索引改成每次刷新计算一次，并复用缓冲区。

| 指标 | 修复前 | 修复后 |
| --- | ---: | ---: |
| CPU 帧时间 P95 | 28.32 ms | 8.69 ms |
| 超过 16.67 ms 的帧 | 20 / 120 | 0 / 120 |
| GC 分配 P95 | 64.002 MiB | 0 B |
| 有 GC 数据的帧 | 120 / 120 | 120 / 120 |

修复前第 120 帧可通过 `profiler_frame_paths` 回查 `RefreshList → RebuildIndex → FillIndex`，并通过 `profiler_gc_callstacks` 将 64 次主线程分配定位到 `AllocateScratch()`。修复后代表刷新帧无该分配。隔离验收归档两个原始捕获、运行日志、场景和脚本、帧范围及 SHA256。

v0.4.0 的改动随 v0.4.2 发布，提供 `profiler-compare`。验收使用上述两份真实 IL2CPP 汇总回放，核对 CPU P95、超预算帧数、GC 分配差值与慢帧编号。补充验证 GC 缺测、预算或有效帧数不一致以及损坏输入。对照阶段可在关闭 Editor 后运行。

v0.4.1 的改动随 v0.4.2 发布，为 `profiler-compare` 增加可选的热点排名对照。用同一批捕获的 JSON 验收跨进程线程配对、按有效帧归一化、峰值样本回查，以及单侧记录、线程歧义与帧范围不匹配。原有仅对照汇总的调用保留原输出。

### 官方 CLI 1.0 编译能力回移

v0.4.2 回移常驻 Editor 的 `recompile --strict`。验收标准是在隔离 Unity 2022.3.23f1 工程中从未改动的脚本重新检出警告，核对错误与警告的退出码及位置，修复后在同一 Editor 重连。复验普通 `recompile` 和旧包升级提示。 [Unity CLI 命令参考](https://docs.unity.com/en-us/unity-cli/reference/editor-project-commands)

### 官方 CLI 的 batchmode 日志回传

v0.4.3 为 `upipe run --log-file` 增加 stderr 实时回传，`--no-tail` 只写文件。用隔离 Unity 2022.3.23f1 工程验证操作结束前可读到日志、退出时日志收齐、启动失败和超时保持原退出码，以及 stderr 与 `--json` 单信封独立。 [Unity CLI 官方说明](https://discussions.unity.com/t/unity-cli-1-0-0-beta-11-is-rolling-out/1737353)

### 官方 CLI 的常驻 Editor Console 跟踪

v0.4.4 增加 `upipe logs` 和 `--follow`，支持严重级别、初始尾部条数、编译诊断和会话游标。验收覆盖隔离 Unity 2022.3.23f1 的真实编译错误、域重载续读、会话变更、超时及取消。 [Unity CLI 官方说明](https://docs.unity.com/en-us/unity-cli/release-notes/2026/october)

### v0.4.5 与后续顺序

1. 增加 `upipe wait ready`，等待指定 Editor 的冷启动、编译或域重载结束。隔离 Unity 2022.3.23f1 验收编译失败、修复、超时及取消。成功时应能立即执行下一条 Editor 命令。
2. 增加 `upipe wait test --run-id ID`，复用 `test-status --wait` 按指定 Run ID 读取异步测试终态。验收跨 PlayMode 重载、失败、取消、超时、旧 Run ID 和 NUnit 导出，保留原有 `--json` 单信封和退出码。 [Unity CLI 等待命令参考](https://docs.unity.com/en-us/unity-cli/reference/editor-project-commands#wait-for-editor-work-to-finish)
3. v0.4.6 增加 `upipe player-run`，使用显式 exe 复跑已有 Windows IL2CPP 开发包，复用启动场景等待、截图和日志。隔离工程验收同一产物连续启动、全目录 SHA256 一致、产物缺失提示、超时和取消后的进程回收，以及原 `build-run` 的结果兼容。 [Unity CLI 构建命令参考](https://docs.unity.com/en-us/unity-cli/reference/editor-project-commands#projects-builds-and-templates)
4. v0.4.7 在 Windows Runner 模板中接入可选的 Player 启动截图阶段。用同一套候选包在本机 Windows 先验收测试、构建、运行与归档，再在有授权 Unity 的自托管 Runner 上复验。验证测试失败跳过构建和启动、Player 超时保留日志和原退出码。
5. v0.4.8 修复 `pkg-install` 重复写入相同文件的问题。隔离工程从 UPM `.37` 升级到 `.38`，逐文件核对 SHA256 和修改时间。升级时只写新增和内容变化的文件，原包重装应返回 `written=0`。验证只读拒绝、`--dry-run`、`--prune` 和升级后 Editor 连接。
6. v0.4.9 修复资产导入进程在域重载后误报构建中断的问题。在隔离 Unity 2022.3.23f1 工程中，构建期间启动导入进程，验收成功和真实失败，再让排队中的请求因主 Editor 域重载而中断。每轮对照提交 ID、CLI 最终结果、`build_status` 与实际构建次数，禁止自动重发。
7. 后续执行本文开头的 v0.5 至 v1.0 计划。本机隔离目录的回归、干净系统和自托管 Runner 分别记录。

## 历史发布基线

**v0.4.5**（2026-12-11，`cfeef29`）已发布。增加 Editor 就绪等待和按 Run ID 接续异步测试。三平台 CI 通过，11 个附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.4.5)

**v0.4.4**（2026-12-11，`637fc9b`）已发布。新增常驻 Editor Console 快照和实时跟踪，验收了 C# 编译诊断、域重载和会话更换。三平台 CI 通过，11 个附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.4.4)

**v0.4.3**（2026-12-11，`ba19e42`）已发布，增加 batchmode Editor 日志实时回传。三平台 CI 通过，11 个附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.4.3)

**v0.4.2**（2026-12-11，`fdf2733`）已发布，包含 v0.4.0 和 v0.4.1 的 Profiler 汇总与热点对照，以及常驻 Editor 的严格重编译。三平台 CI 通过，11 个附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.4.2)

**v0.2.1**（2026-12-03，`5340a35`）已发布。隔离 Unity 2022.3.23f1 验证了 `watch test` 的保存合并、NUnit 输出、编译失败恢复和取消回收。三平台 CLI CI 通过，11 个公开附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.2.1)

**v0.2.0**（2026-12-02，`5ebfa71`）已发布。Windows CLI 和 UPM 在隔离 Unity 2022.3.23f1 工程完成回装、EditMode 测试、IL2CPP 开发版启动和超时恢复，11 个附件回下载后 SHA256 一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.2.0)

**v0.1.34**（2026-11-27，`c3084cc`）已发布。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.34)

- `asset-check` 检查缺失、无效或孤立的 `.meta`、重复 GUID，以及文本 Prefab、Scene 中无法解析的引用。结果包含资产、节点、组件和字段。
- `asset-impact` 支持 Git 提交区间、P4 已提交 Changelist 及快照对比。它报告直接和间接受影响的 Prefab、Scene，并标出本次新增的失效引用。
- 验收已通过。隔离 Unity 2022.3.23f1 工程中，Git 与 P4 报告一致。移动材质后没有新增失效引用，删除材质后定位到 5 处失效引用，下一次变更新增了 2 处 GUID 歧义。现有 JSON 契约通过回归，11 个发布附件回下载后 SHA256 全部一致。

**v0.1.35**（2026-11-27，`6c06dde`）已发布。`asset-summary` 支持 Markdown 和 JSON，隔离快照的 Git、P4 报告一致。11 个附件回下载后 SHA256 全部一致，Windows CLI 的两种输出与验收记录一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.35)

**v0.1.36**（2026-11-27，`142d91b`）已发布。`asset-blame` 支持 Git 和 P4 字段历史，隔离工程验证了同名节点、跨移动追溯、字段不存在和历史不足。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.36)

**v0.1.37**（2026-11-27，`978db42`）已发布。`asset-conflict` 支持 Git 和 P4 三方只读比较，隔离工程验证了独立和同值修改、异值冲突及删除修改冲突。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.37)

**v0.1.39**（2026-11-27，`8669713`）已发布，一并交付 v0.1.38 的 `profiler_overlaps`。CPU 样本重叠已用隔离 Editor 和 IL2CPP 开发 Player 的捕获复验。自定义命令二进制标准输入与输出已用隔离 Editor 验收，Player 二进制链路列入 v0.1.40。11 个发布附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.39)

**v0.1.40**（2026-11-27，`c21e5f8`）已发布。后台任务支持实时日志和按序号续读。隔离 Editor 与 Windows IL2CPP 开发 Player 验证了续读和二进制往返，11 个发布附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.40)

**v0.1.41**（2026-11-27，`5a9b354`）已发布。Git / P4 变更选测、按失败用例重跑和 NUnit XML 已在隔离 Unity 2022.3.23f1 上验收。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.41)

**v0.1.42**（2026-11-27，`87cb216`）已发布。临时 batchmode Editor 支持自定义命令和 EditMode、PlayMode 测试，验证了已有 Editor 保护、失败、超时、Ctrl+C 和日志回传。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.42)

**v0.1.46**（2026-11-28，`eaa6630`）已发布，包含 v0.1.43 至 v0.1.45。隔离 Unity 2022.3.23f1 验证了临时 batchmode Editor 构建，以及 Windows x64 IL2CPP 开发 Player 的 3D、屏幕空间和 World Space Canvas 预览。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.46)

**v0.1.47**（2026-11-28，`f37bd52`）已发布。文本 `.asset` 对象、字段和引用变化已用隔离 Unity 2022.3.23f1 的 Git / P4 快照验收。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.47)

**v0.1.48**（2026-11-28，`9e75763`）已发布。Windows Runner 模板和脚本已验证选测、失败留档、超时回收与 IL2CPP 恢复构建。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.48)

**v0.1.49**（2026-11-28，`b8ded8b`）已发布。UnityYAMLMerge 已在隔离工程验证 Git 和 P4 Snapshots 的三方合并预演及候选回读。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.49)

**v0.1.50**（2026-11-28，`4a093a5`）已发布。隔离 Unity 2022.3.23f1 Built-in IL2CPP Player 验证了 SpriteRenderer 的 Sprite 和 Renderer 材质槽替换、同帧截图及进程回收。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.50)

**v0.1.51**（2026-11-28，`3280850`）已发布。隔离 Unity 2022.3.23f1 Built-in IL2CPP 工程验证了 UGUI Image 的 Sprite 和 Material 替换、Overlay 与 Camera Canvas、嵌套遮罩、九宫格和进程回收。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.51)

**v0.1.52**（2026-11-28，`e2dbefd`）已发布。隔离 Unity 2022.3.23f1 图形 Editor 验证了 Game View 按需捕获、资产缩略图等待和严格新帧检查。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.52)

**v0.1.53**（2026-11-28，`cc2bd9f`）已发布。隔离 Unity 2022.3.23f1 工程验证了 URP 14 单 Base 相机及 Base/Overlay 堆栈的场景替换预览。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.53)

**v0.1.54**（2026-11-28，`5261d86`）已发布。Editor Mono、Editor Interpreter 和 Windows IL2CPP 开发 Player 验证了同文件 partial 类、未改方法、签名拒绝及回滚。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.54)

**v0.1.55**（2026-11-28，`29928f7`）已发布。隔离 Unity 2022.3.23f1 用两套命名配置实际构建并启动 Windows IL2CPP Player，预检、无效配置及构建后设置回读均已验收。11 个附件回下载后 SHA256 全部一致。 [发布记录](https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.55)

## 历史版本交付与验收标准

以下保留从 v0.1.35 到 v0.2.7 的各版交付范围与验收标准。

| 版本 | 交付 | 验收标准 |
| --- | --- | --- |
| v0.1.35 | `asset-summary` 输出可用于 Git PR 或 P4 CL 评审的 Markdown，并提供结构化 `--json`。复用资产影响和结构差异，汇总资产增删移动、节点与字段变化、间接受影响的 Prefab/Scene 和新增失效引用。 | 同一批 Git 与 P4 快照的报告内容一致。覆盖资产移动、嵌套 Prefab、同名节点、先前已有的失效引用、未扫描文件和零变更。Markdown 的首个报告章节列出新增失效引用，JSON 保持单信封。 |
| v0.1.36 | 字段历史追溯。由 Prefab 或 Scene 的对象和字段定位最近一次修改，回传提交或 CL、作者和时间。 | 对照 Git 提交和 P4 Changelist 原记录验证。同名节点能区分，资产移动后可继续追溯，字段不存在或历史不足时状态明确。 |
| v0.1.37 | 三方冲突解释。读取基线和双方快照，按资产、节点及字段展示分歧。 | 使用 Git 和 P4 快照验证双方改不同字段、同字段同值、同字段异值，以及一方删除另一方修改。报告可回溯到三侧原始值。执行前后工作状态一致。 |
| v0.1.38 | Profiler 重叠样本分析。对已有捕获中的线程和帧区间计算时间重叠，并定位原始样本。 | 隔离 Editor 和 IL2CPP 开发 Player 的已保存捕获都能复验。验证同线程重叠、不同线程同一时间段、边界相接和缺测帧。结果与样本时间一致。 |
| v0.1.39 | 自定义命令支持二进制标准输入与输出。 | 用含 NUL 字节的样本验证往返哈希，测空输入、输出中断、超时与取消。结构化日志走 stderr，原有 `--json` 模式通过回归。 |
| v0.1.40 | 后台自定义命令实时分级日志。`upipe job` 按日志序号续读，日志走 stderr。日志过期或任务失效时给出明确状态。 | 隔离 Unity 2022.3.23f1 Editor 验证任务结束前收到日志、断线续读无重复和遗漏、并发读取互不影响、保留窗口溢出和域重载失效。回归取消、超时、失败、`--json` 单信封和 `--stdout` SHA256，并在隔离 IL2CPP 开发 Player 验收日志和二进制往返。 |
| v0.1.41 | Git / P4 变更影响到测试程序集的选测、失败用例重跑和 NUnit XML。 | 同一批 Git / P4 快照选出一致的测试程序集。验证依赖变更、脚本删除或移动、无匹配、无法判定时的保守回退。NUnit 汇总与现有终态结果一致。 |
| v0.1.42 | 启动临时 batchmode Editor 的 CI 入口，先覆盖自定义命令与测试，后续扩展构建。 | 无常驻 Editor 的隔离工程可启动、执行并正常退出。验证编译失败、启动失败、超时、取消、日志落盘及进程回收。 |
| v0.1.43 | 临时 batchmode Editor 的 Player 构建。沿用预检、确认和 BuildReport，等待同一构建 ID。 | 隔离 Unity 2022.3.23f1 验证预检及未确认时无产物、真实构建及正确输出、构建失败回传、超时与取消后回收进程，以及后续构建恢复。 |
| v0.1.44 | Unity 2022.3 本地 Scene Preview。首版在独立开发 Player 中预览一个 Prefab，随包携带依赖清单。 | Windows x64 上回装正式包。验证按目标平台打包、嵌套 Prefab 和传递依赖、重复加载、缺失依赖、损坏包、宿主场景和进程回收。失败沿用 `--json` 单信封和退出码 `20`。 |
| v0.1.45 | 本地 Scene Preview 支持屏幕空间 Canvas 和横竖屏 PNG。 | 隔离 Unity 2022.3.23f1 IL2CPP 开发 Player 验证 Overlay、Camera、嵌套 Canvas 和布局回读，验证没有受支持绘制目标时返回 `20`。回归 3D 默认尺寸、取消和清理。 |
| v0.1.46 | 本地 Scene Preview 支持独立 World Space Canvas。 | 隔离 Windows x64 IL2CPP 开发 Player 验证旋转、缩放、多个根画布和横竖屏取景，零面积返回 `20`。回归屏幕空间 Canvas、3D 和进程回收。 |
| v0.1.47 | `asset-diff` 和 `asset-summary` 支持文本 `.asset` 的对象、字段、数组差异，以及各侧引用解释。 | 隔离 Unity 2022.3.23f1 生成同一批 Git / P4 快照，覆盖子对象、数组、同文件引用、目标移动和删除、真实二进制资产提示。回归旧 `--json` 和退出码。 |
| v0.1.48 | Windows Runner CI 模板和结果留档，复用选测、NUnit XML 和 batchmode 构建。 | 验证零匹配、测试失败时仍归档结果和日志、构建失败退出码、超时回收。 |
| v0.1.49 | `asset-merge-preview` 使用 UnityYAMLMerge 预演 Prefab 和 Scene 三方合并。 | 用 Unity 2022.3.23f1 验证双方独立编辑和同值修改、同字段冲突、删除修改冲突。回读候选文件及相对双方的差异，核对源工作区状态。 |
| v0.1.50 | 在隔离 Player 的 Built-in 宿主场景按完整节点路径替换 SpriteRenderer 的 Sprite 或 Renderer 的指定材质槽，用场景相机输出同帧前后 PNG。 | 用隔离 2022.3.23f1 Windows x64 IL2CPP 开发 Player 核对目标和周边像素、资产哈希、失败回传及正常退出、超时和 Ctrl+C 的进程回收，回归 Prefab 预览。URP 单独评估兼容性。 |
| v0.1.51 | 在 Built-in 场景按节点预览 UGUI Image 的 Sprite 和 Material，先验收 Sprite，再补 Material。 | 在隔离 2022.3.23f1 IL2CPP Player 验证 Overlay、Camera Canvas、嵌套遮罩与九宫格，核对同帧前后 PNG、目标外像素、源资产哈希及超时和 Ctrl+C 后的进程回收。回归现有预览、`--json` 和退出码。 |
| v0.1.52 | Editor 截图支持按需打开 Game View，资产缩略图支持限时等待。 | 验证 Game View 关闭、暂停无新帧、冷启动缩略图生成和超时。回传来源与帧状态，回归严格新帧选项。 |
| v0.1.53 | URP 14 场景预览先支持 SpriteRenderer 和 Renderer 材质槽替换。URP 的 UGUI 与 Prefab 预览单独验证。 | 新建隔离 2022.3.23f1 工程验收单 Base 相机、Base/Overlay 堆栈、两种替换和目标外像素，回归 Built-in。验收后按 `AGENTS.md` 归档并清理工程与 Unity Hub 条目。 |
| v0.1.54 | Method Reload 兼容修复，沿用现有 HotReload 入口。 | Editor 和 IL2CPP 开发 Player 分别验证 partial 类、未改方法、签名变化拒绝及恢复。 |
| v0.1.55 | batchmode 构建通过 `--config` 从项目的 `.upipe/builds.json` 读取目标、场景、选项与输出路径。 | 两套配置实际构建并启动 Player 核对启动场景和开发标志。验证预检解析值、配置语法或 Unity 校验失败时的 JSON 和退出码，以及构建前后 Editor 设置回读。 |
| v0.1.56 | `asset-conflicts` 直接读取 Git 索引和 P4 待 resolve 项。 | 在隔离 Unity 2022.3.23f1 生成同批资产，实测可合并、需人工处理、删除与修改、原生二进制和零冲突，核对工作区与冲突状态前后一致。 |
| v0.1.57 | `asset-resolve` 默认预演，显式确认计划后应用单个 Git Prefab 或 Scene。 | 验证 UnityYAMLMerge 干净合并、选择现有的一侧、预演后状态漂移拒绝，以及索引落盘失败后文件与索引保持原状。用 Unity 重新加载应用后的 Prefab 和 Scene。 |
| v0.1.58 | URP 14 场景 UGUI Image 替换预览，先 Sprite，再 Material。 | 验证 Overlay、Camera Canvas、同帧截图、遮罩、相机堆栈、源资产哈希及进程回收。 |
| v0.1.59 | `repo-check` 只读检查 Git 提交和 P4 已提交 CL，可按严重级别阻断 CI。 | 对照 Unity 2022.3.23f1 生成的正常和异常快照，核对序列化模式、.meta 配对、UPM 锁定、Git LFS 规则和指针。验证退出码、P4 的 Git LFS 不适用状态及工作区哈希。 |
| v0.1.60 | `repo-check --base` 对比 Git 或 P4 基线，仅以新增问题阻断 CI。 | 使用隔离 Unity 2022.3.23f1 工程生成 Git 和 P4 快照，交叉验证历史问题、移动、删除、新增告警和错误、无基线时的 JSON 兼容性及工作区哈希。 |
| v0.1.61 | `repo-check --shelved` 以明确的 P4 已提交 CL 为基线，只读检查搁置变更。 | 使用 Unity 2022.3.23f1 生成的资产，在隔离 P4 验证新增、编辑、删除和移动，拒绝基线不匹配和权限覆盖不完整，检查前后工作区不变，复验现有 JSON 与退出码。 |
| v0.1.62 | Windows Runner 模板接入 Git 变更和 P4 搁置体检、引用影响报告和 CI 阈值。 | 隔离 Unity 2022.3.23f1 和 P4 验证历史问题、净增失效引用、扫描不完整、阻断时仍留档。Git 通过后按同一对提交选测并归档 NUnit XML，P4 只读评审。 |
| v0.1.63 | URP 14 独立 Prefab 预览，先做 3D，再做 UGUI。 | 隔离 Windows IL2CPP Player 验证嵌套 Prefab、材质、相机、遮罩、缺失依赖和进程回收。 |
| v0.1.64 | `preview-batch` 批量截图和视觉回归，输出差异图及 JSON 汇总。 | Windows IL2CPP Preview Player 验证 Prefab 重复截图稳定、场景替换前后基准、可调阈值、尺寸变化、缺失依赖和单项超时后的完整汇总。 |
| v0.2.0-rc.1 | 稳定现有 CLI、离线仓库检查和 Windows Unity 工作流，准备本地候选包。 | GitHub Actions 在 Windows、macOS 和 Linux 构建、静态检查并测试 CLI，覆盖含中文与空格的项目路径、JSON 单信封和退出码。Windows 用隔离 Unity 2022.3.23f1 验证 Git 基线选测、NUnit、IL2CPP 构建与启动、失败后的恢复和进程回收，并复验 P4 搁置评审。候选记录验收证据和包的 SHA256。 |
| v0.2.1 | `watch test` 监听项目脚本及编译配置。保存稳定后由临时 Editor 导入和编译，按名称过滤器跑测试，每轮输出日志和 NUnit XML。文件监听只读取项目目录。 | 用没有版本管理的隔离 Unity 2022.3.23f1 工程验证连续保存合并为一轮、编译失败后继续监听、保存修复后测试通过、取消回收 Editor。验证 `--json` 单信封和现有退出码。 |
| v0.2.2 | `build-run` 按命名配置构建 Windows Development Player，启动该次构建产物，渲染启动场景主相机并归档 PNG、Editor 和 Player 日志。 | 隔离 Unity 2022.3.23f1 实际构建并启动 Windows IL2CPP 开发 Player，核对启动场景、PNG 和两份日志，检查进程已退出。 |
| v0.2.3 | `preview` 和 `preview-batch` 可按 UGUI Image 节点裁切替换前后图，批量入口可生成离线 HTML 报告。 | 隔离 Unity 2022.3.23f1 Built-in 和 URP Player 验证节点定位、遮罩、局部 PNG 与全图的像素一致性。移动整个输出目录后核对 HTML 图片和日志链接。 |
| v0.2.4 | `build-run` 支持等待指定活动场景并在该场景连续活动指定帧数后截图。 | 隔离 Unity 2022.3.23f1 Windows IL2CPP Player 验证异步切场景、等待后的画面、目标未激活时的超时及进程回收，回归默认启动截图与 `--json` 退出码。 |
| v0.2.5 | 提供本地 CLI 的 JSON 命令清单，并随 CLI 分发同版本的 Pipeline Skill，支持查看和定向安装。 | 在无 Editor、无仓库的目录运行发布版 CLI，按清单构造 `build-run`、`watch test` 和 `preview-batch` 调用，核对类型、默认值和子命令。定向安装到隔离目录并验证 Skill 版本、文件哈希和已有技能。回归 Unity 2022.3.23f1 的实例发现、`--json` 和现有退出码。 |
| v0.2.6 | `open` 启动或复用指定工程的常驻 Editor，等 Pipeline 就绪后交给后续命令使用。 | 用隔离 Unity 2022.3.23f1 验证冷启动、并发复用、CLI 退出后 Editor 仍可调用、域重载后的脚本回读、启动超时和进程回收。 |
| v0.2.7 | `test-status` 按 Run ID 读回异步测试，支持等待、失败或计数视图及 NUnit XML。 | 隔离 Unity 2022.3.23f1 的常驻 Editor 中，从另一次 CLI 调用接续同一轮 EditMode 和 PlayMode 测试。验证 PlayMode 域重载、失败、零匹配、等待超时及旧 Run ID 被拒，核对 NUnit 与原有 `test` 回传。 |
| v0.2.8 | `compile` 在临时 batchmode Editor 中输出脚本诊断，`--strict` 做全量编译。 | 验证正常编译、缓存命中后的警告、语法错误、修复及超时回收，核对 `--json` 和退出码。 |
| v0.2.9 | `test-cancel` 按 Run ID 取消活跃的异步测试。 | 在隔离 Unity 2022.3.23f1 工程中验证过期 ID 被拒且新一轮仍通过、取消 PlayMode 后按同一 ID 读到退出码 `22`、旧包拒绝和原有不带 ID 的命令兼容。用传输测试验证回执丢失时的单次请求。 |

### Scene Preview 可行性记录

Unity 2022.3.23f1 的隔离实验采用 AssetBundle。Windows x64 IL2CPP Development Player 从依赖清单加载嵌套 Prefab 及其引用的 TextAsset，在临时场景中实例化，随后卸载场景及本次加载的 Bundle。源资产和 `.meta` 的哈希一致，宿主场景保持激活。不存在的源资产、缺失依赖和损坏包均返回结构化退出码 `20`，同一 Player 随后再次加载成功。实验运行于 `-batchmode -nographics`，画面和项目专有组件仍待验收。

产品入口采用显式启用的独立预览 Player，以进程隔离项目脚本的全局状态。构建与预览须使用匹配的目标平台，并在回装验收中确认包内组件所需类型保留。官方 Project Service 的内容归档和浏览器预览另需 Unity 服务链路。 [Unity 2022.3 AssetBundle 文档](https://docs.unity3d.com/2022.3/Documentation/Manual/AssetBundles-Dependencies.html) · [Unity Pipeline 官方说明](https://discussions.unity.com/t/unity-pipeline-1-0-0-pre-1-is-out/1741564)

## 交付检查

- 新增读操作沿用退出码 `0`、`2`、`20`、`21`。报告里有问题时，读取成功仍返回 `0`。其他命令继续遵守现有退出码契约。
- 候选版记录源码提交、验收工程版本、测试结果及包的 SHA256。发布后回下载全部附件，逐个核对候选包与发布文件。
- GitHub 上的 `vX.Y.Z-rc.N` 草稿须标记为预发布。发布流程按当前 `main` 的准确提交核对 CI、草稿目标和验收附件，发布后的候选版保留预发布标志，Latest 仍由稳定版使用。
