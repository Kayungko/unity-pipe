# 更新日志

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### Added

- UPM `0.6.0-2022.61` 新增 `set_serialized_fields`。一次预检同一组件的多项原值、类型和引用，明确提交后统一应用。场景由调用方另行保存，Prefab 一次保存后重新加载核对。校验失败时恢复文件和受影响的实例覆盖。
- UPM `0.6.0-2022.60` 增加只读 `resolve_target`，按场景或 Prefab 路径列出同名节点和重复组件，支持字段回读与重载后按全局 ID 复核。GameObject、组件和序列化字段的相关读写命令遇到歧义时返回失败。场景修改命令拒绝直接修改持久化的 Prefab 对象。
- UPM `0.6.0-2022.59` 的 `get_scene_hierarchy` 支持从场景节点、Prefab 或其子节点开始查询。用 `depth` 限制层数，传 `include_components=false` 跳过组件枚举。无参和只传 `path` 时保留原有返回结构。

### Fixed

- `upipe exec screenshot` 遇到无相机、参数无效等明确的 `result.success=false` 时返回退出码 20，并将原始结果保留在 `error.data`。正常截图仍返回 0。
- UPM `0.6.0-2022.62` 修复了无图形设备时 `screenshot` 调用 `Camera.Render()` 可能导致 Unity 2022.3 Editor 崩溃的问题。此时命令返回失败，退出码为 20。
- Unity 2022.3 后台 Editor 的 `recompile --strict` 可能遗漏尚未导入的新脚本。UPM `0.6.0-2022.58` 会先导入变更，再请求全量编译。脚本错误和其他程序集中的编译警告均返回退出码 20。仅因警告失败时，CLI 会等待域重载，避免后续命令发往正在退出的旧域。

### Changed

- **文档维护迭代（过时引用与漏登记项清理，无代码改动）**：README「文档」区与目录树补录 `docs/RECIPES.md` / `docs/BACKLOG.md`（两者实际存在但从未登记），升级示例版本跟进 v0.1.12；ARCHITECTURE.md 残留的 0.5 时代"5 处改动 × 9 文件"适配规模描述更正为双层补丁体系（与 package/ADAPTATION-2022.md 对齐）；LICENSE-NOTES.md 的包来源基线同步至 0.6.0-exp.1（rev `27af91a9`）并注明兼容层 + 演进层两类修改；CLAUDE.md 规则模板及技能/规则/迁移文档中 6 处 `§13` 引用统一为 `6.4`——全局 CLAUDE.md 已重构为与 AGENTS.md 1:1 镜像的章节结构，两侧模板编号至此对齐（行为面影响：`--apply-rules` / `--upgrade-rules` 渲染的规则块标题由 `## 13.` 变为 `### 6.4`，与 AGENTS.md 侧一致）；BACKLOG 勾销两项实际已完成条目（README 0.5 残留、CHANGELOG compare 链接）。

## [0.7.2] - 本地候选

- `preview-batch` 支持 `resolutions` 按尺寸展开用例，分别比较全图和节点基线并生成 HTML 报告。
- Pipeline `0.6.0-2022.50` 为专用预览 Player 增加 Prefab 节点截图能力。单次使用 `preview --capture-node /Panel/Title`，批次使用 `captureNode`，两张图来自同一次渲染。

## [0.7.1] - 本地候选

- `preview --clip Stretch --time 0.5` 和批次清单的 `clip`、`time` 支持 Prefab 动画定时采样。JSON 和 HTML 报告记录片段名、采样秒数和片段时长。
- 请用 Pipeline `0.6.0-2022.49` 重建专用预览 Player。未指定采样参数时沿用原有预览入口。

## [0.7.0] - 本地候选

- `preview-batch --reuse-player` 支持同批次内连续加载多个版本的资产，共用 Player 进程及日志。批次结束后回收进程，默认逐项启动的行为不变。
- Pipeline `0.6.0-2022.48` 为专用预览 Player 增加串行请求和逐项资源卸载。使用新选项前需要重建预览 Player。

## [0.6.2] - 2026-12-12

- CLI 的命令失败和任务等待结果增加可选 `error.guidance`，区分参数错误、能力不可用、命令拒绝、一般失败和结果未知。保留单信封、退出码及原始诊断。
- Pipeline `0.6.0-2022.47` 为参数校验、命令查找及执行异常提供独立错误码，避免把执行异常中的同名文案识别成缺少命令。

## [0.6.1] - 本地候选

- `help <命令名> --inputs` 返回结构化输入 schema，保留参数默认值及必填标记。普通帮助输出保持原格式。
- Pipeline `0.6.0-2022.46` 补充枚举、Flags、嵌套参数和显式字符串选项提示。序列化字段描述新增 Unity 索引与枚举底层值对照，写入规则不变。
- 修复 JSON 请求漏传无默认值的必填值类型时自动补零并执行的问题。显式零和已声明的默认值仍按原规则绑定。

## [0.6.0] - 本地候选

- CLI 新增 `commands --effect`，可结合标签、搜索、分组及完整参数浏览 Editor 或开发 Player 的实时目录。旧包未确认筛选时返回协议错误 30。
- Pipeline `0.6.0-2022.45` 补齐 Unity 2022 内置命令的效果声明，未声明的自定义命令仍为 `unknown`。

## [0.5.5] - 本地候选

- `upipe sequence --report-dir` 可生成包含步骤结果、截图、增量 Console 日志和失败定位的离线 HTML 与 JSON 报告。缺失证据单独标注。
- Pipeline `0.6.0-2022.44` 增加开发 Player 的 `runtime_screenshot`，区分屏幕截图和单相机重绘。Editor 通过 Game View 按实际宽高比截图。

## [0.5.4] - 本地候选

- 新增 `upipe sequence --file`，在同一个 Play Mode 或开发 Player 实例上按序执行查询、交互、等待和断言。首个失败停止并回传步骤编号、已完成结果及不确定的写操作状态。
- CLI 复用 Pipeline `0.6.0-2022.43`。同步 schema、示例与随包 Skill。

## [0.5.3] - 本地候选

- 新增 `upipe wait runtime`，按节点存在性、文本、激活和控件状态、活动场景等待目标值或变化。超时、取消、断连保持单信封 JSON 与既有退出码，保留最后观测。
- Pipeline `0.6.0-2022.43` 的 `runtime_query` 增加 `sceneOnly`，可读取没有根节点的活动场景。同步 CLI schema 和 Pipeline Skill。

## [0.5.2] - 本地候选

- Pipeline `0.6.0-2022.42` 新增 `runtime_interact`，按路径或实例 ID 操作 UGUI Button、Toggle、Slider 和 InputField。检查遮挡、激活状态、CanvasGroup 和控件可交互性，区分输入前拒绝与输入后验证失败。
- `runtime_query` 增加 `components[].control`，可独立复查控件状态。同步随包 Pipeline Skill。

## [0.5.1] - 本地候选

- Pipeline `0.6.0-2022.41` 新增只读 `runtime_query`。在 Play Mode 和开发 Player 中按场景、路径、名称、实例 ID、父节点或组件查询，分页回读运行时层级、激活状态和 UGUI / TMP 文本。

## [0.5.0] - 本地候选

- Pipeline `0.6.0-2022.40` 恢复可选 Input System 引用，修复 Unity 2022 启用新输入后编译失败。Play Mode 和开发 Player 可发现并执行 `simulate_key`、`simulate_pointer`，命令标记为有状态操作。
- Edit Mode、Legacy、设备不可用和非法输入通过原有 JSON 错误信封返回退出码 20。成功仅表示输入事件已注入。

## [0.4.9] - 已发布

- Pipeline `0.6.0-2022.39` 修复域重载后资产导入进程把正在执行的构建误标为 `interrupted` 的问题。CLI 只提交一次，继续按原构建 ID 读取最终报告。

## [0.4.8] - 本地候选

- `pkg-install` 仅写入新增和内容变化的文件，保留相同文件的修改时间。重复安装相同包时 `written` 返回 0，原有只读检查和 `--prune` 行为保持不变。

## [0.4.7] - 本地候选

- Windows Runner 模板可在测试、构建通过后启动 Windows IL2CPP 开发 Player，归档启动截图、帧回执和日志。

## [0.4.6] - 本地候选

- 新增 `player-run`，直接复跑已有 Windows IL2CPP 开发包，复用启动场景等待和截图，并留档 Player 日志。

## [0.4.5] - 2026-12-11

- 新增 `wait ready`，等待指定 Editor 就绪并确认主线程可执行命令。
- 新增 `wait test --run-id`，复用 `test-status --wait` 接续异步测试。

## [0.4.4] - 2026-12-11

- `logs` 可查询或持续读取常驻 Editor Console，保留会话游标并结构化可解析的编译诊断。

## [0.4.3] - 2026-12-11

- `run --log-file` 实时转发临时 Editor 日志到 stderr，`--no-tail` 可只写文件。结果保留 `--json` 单信封。

## [0.4.2] - 2026-12-11

- `recompile --strict` 在常驻 Unity Editor 全量编译，并以退出码 `20` 和 JSON 回传编译错误或警告。需要 Pipeline `0.6.0-2022.38`。

## [0.4.1] - 本地候选

- `profiler-compare` 支持离线对照两份热点排名，按有效帧归一化调用数和耗时，保留原始峰值样本索引。

## [0.4.0] - 本地候选

- 新增 `profiler-compare`，离线对照两份 Profiler 汇总，保留帧范围和慢帧编号，区分 GC 实测零与缺测，并检查预算和样本数是否可比。

## [0.3.2] - 2026-12-07

- `preview-batch --html` 归档实际参与比较的基线 PNG，在离线报告并列显示基线和预览结果。

## [0.3.1] - 2026-12-07

- 新增 `asset-package-import`。默认只读预检包内 GUID、目标路径和已安装的 UPM 依赖。确认时重新检查，并在导入后回读 GUID。

## [0.3.0] - 本地候选

- 新增 `asset-package-inspect`，离线读取 `.unitypackage` 的资产路径、GUID、元数据状态和包哈希。
- 新增 `asset-package-export`，在 Unity Editor 导出指定资产和文件夹，可选附带依赖，并保护同名输出。

## [0.2.9] - 2026-12-07

- 新增 `upipe test-cancel --run-id`，仅取消指定的异步测试。可继续用 `test-status` 读取取消结果，旧 Run ID 和不支持定向取消的包会被拒绝。

## [0.2.8] - 本地候选

- 新增 `upipe compile`，在临时 batchmode Editor 中编译 C#，回传带位置的编译诊断并留存 Editor 日志。可用 `--strict` 将编译警告作为失败。

## [0.2.7] - 本地候选

- 新增 `test-status`。可按 Run ID 读回异步测试，按需等待、获取失败详情或输出 NUnit XML。

## [0.2.6] - 本地候选

- 新增 `open`，按工程启动或复用后台 Editor，Pipeline 就绪后回传 PID。CLI 退出后可继续用同一实例执行编译、测试和场景命令。

## [0.2.5] - 本地候选

- 新增 `schema`，可在 Unity 关闭时读取本地 CLI 命令、参数类型和默认值。CLI 内置 Pipeline Skill，支持 `plugin show` 和按名称安装。

## [0.2.4] - 本地候选

- `build-run` 支持按活动场景路径和连续帧数等待后截图。回传就绪帧和截图帧，等待超时时保留构建与 Player 日志。UPM 更新至 `0.6.0-2022.33`。

## [0.2.3] - 本地候选

- UGUI Image 替换预览支持按节点裁切。批量预览可生成离线 HTML 报告，查看替换前后图、差异图和各项结果。UPM 更新至 `0.6.0-2022.32`。

## [0.2.2] - 本地候选

- 新增 `build-run`，用命名配置构建 Windows Development Player，启动对应产物，归档启动场景主相机截图及 Editor、Player 日志。UPM 更新至 `0.6.0-2022.31`。

## [0.2.1] - 本地候选

- 新增 `watch test`。监听脚本和编译配置的保存，合并连续改动，在临时 batchmode Editor 编译并按测试名称过滤器执行，每轮留档结果、Editor 日志和已完成测试的 NUnit XML。

## [0.2.0-rc.1] - 本地候选

- 补充含中文和空格的项目路径下，Git 基线检查的单信封和退出码跨平台回归。

## [0.1.64] - 本地候选

- `preview-batch` 按 JSON 配置批量捕获 Prefab 或场景替换，支持只截图、可调像素阈值、差异图和结构化汇总。单项失败后继续执行。沿用 UPM `0.6.0-2022.30`。

## [0.1.63] - 本地候选

- 独立 Prefab 预览支持 URP 14 的 3D、Screen Space 和 World Space Canvas。沿用独立开发 Player，URP 结果回传渲染管线和临时 Base 相机。UPM 更新至 `0.6.0-2022.30`。

## [0.1.62] - 本地候选

- Windows Runner 支持 Git 基线和 P4 搁置评审，归档仓库体检与新增失效引用，按配置阻断 CI。Git 沿用选测与 NUnit XML。`asset-impact --shelved` 复用 P4 搁置快照。沿用 UPM `0.6.0-2022.29`。

## [0.1.61] - 本地候选

- `repo-check --shelved` 支持将 P4 搁置变更与明确指定的已提交基线比较，检查新增问题，并检测基线、权限和搁置一致性。沿用 UPM `0.6.0-2022.29`。

## [0.1.60] - 本地候选

- `repo-check --base` 对比 Git 提交或 P4 已提交 CL，输出新增、已有和已解决的问题，并仅按新增问题判定 CI 阻断。沿用 UPM `0.6.0-2022.29`。

## [0.1.59] - 本地候选

- 新增 `repo-check`，检查 Git 提交和 P4 已提交 CL 中的 Unity 序列化、资产元数据及 UPM 锁定。Git 另外检查大文件和 Git LFS 指针，支持按严重级别阻断 CI。沿用 UPM `0.6.0-2022.29`。

## [0.1.58] - 本地候选

- URP 14 场景支持 UGUI Image 的 Sprite 和 Material 替换预览，捕获 Overlay Canvas 和 Base/Overlay 堆栈中 Camera Canvas 的同帧前后截图。UPM 更新至 `0.6.0-2022.29`。

## [0.1.57] - 本地候选

- 添加 `asset-resolve`，先预演再用计划 ID 确认应用单个 Git Prefab 或 Scene 冲突。状态漂移会拒绝应用，索引提交失败时恢复工作区文件。沿用 UPM `0.6.0-2022.28`。

## [0.1.56] - 本地候选

- `asset-conflicts` 从 Git 索引或 P4 工作区列出待解决 Unity 资产，支持 Prefab 和 Scene 三方字段解释，以及可选的 UnityYAMLMerge 合并验证。沿用 UPM `0.6.0-2022.28`。

## [0.1.55] - 2026-11-28

- `upipe run -- build` 支持通过 `--config` 从项目的 `.upipe/builds.json` 读取命名构建配置。预检和构建共用目标、场景、选项及输出路径。沿用 UPM `0.6.0-2022.28`。

## [0.1.54] - 2026-11-28

- Method Reload 支持同一文件内同一 partial 类各声明中的 `[HotReload]` 方法。Editor 和开发 Player 推送会在应用前核对 Editor 已编译的方法签名。恢复方法体后可回滚至基线。UPM 更新至 `0.6.0-2022.28`。

## [0.1.53] - 2026-11-28

- URP 14 场景替换预览支持使用 Base 相机渲染 SpriteRenderer 和 Renderer 的同帧前后截图，包含相机堆栈中的 Overlay 内容。UPM 更新至 `0.6.0-2022.27`。
- 在仓库 `AGENTS.md` 记录隔离工程验收后的证据归档、工程删除和 Unity Hub 条目核对。

## [0.1.52] - 2026-11-28

- Game View 在 Play Mode 下按需打开。回传实际截图来源，严格新帧检查验证当前视图和显示器。资产缩略图支持限时等待。UPM 更新至 `0.6.0-2022.26`。

## [0.1.51] - 2026-11-28

- `upipe preview --component image` 支持 Built-in 宿主场景中 UGUI Image 的 Sprite 或 Material 替换，输出同帧前后截图。UPM 更新至 `0.6.0-2022.25`。

## [0.1.50] - 2026-11-28

- `upipe preview` 支持在 Built-in 宿主场景按节点路径替换 SpriteRenderer 的 Sprite 或 Renderer 的指定材质槽。输出同帧前后 PNG 和结构化结果。UPM 更新至 `0.6.0-2022.24`。

## [0.1.49] - 2026-11-28

- 增加 `asset-merge-preview`，用 UnityYAMLMerge 预演 Prefab 和 Scene 三方合并。无冲突时输出候选文件、SHA256 和相对双方的结构差异。UPM 沿用 `0.6.0-2022.23`。

## [0.1.48] - 2026-11-28

- 提供 Windows Runner 的 GitHub Actions 模板及可独立运行的 PowerShell 脚本。归档 NUnit XML、命令结果和 Editor 日志，并保留测试、构建失败及超时的退出码。UPM 沿用 `0.6.0-2022.23`。

## [0.1.47] - 2026-11-28

- `asset-diff` 和 `asset-summary` 支持文本 `.asset` 的对象、字段和两侧引用解释。UPM 沿用 `0.6.0-2022.23`。

## [0.1.46] - 2026-11-28

- `upipe preview` 可为独立 World Space Canvas 按世界坐标和 PNG 宽高比取景。UPM 更新至 `0.6.0-2022.23`。

## [0.1.45] - 本地候选

- `upipe preview` 支持屏幕空间 Canvas 和自定义 PNG 宽高，继续支持 3D Prefab。UPM 更新至 `0.6.0-2022.22`。

## [0.1.44] - 本地候选

- `upipe run -- preview-pack` 打包单个 Prefab 及依赖；`upipe preview` 在专用 Windows x64 开发 Player 中输出 PNG 和结构化结果。UPM 更新至 `0.6.0-2022.21`。

## [0.1.43] - 本地候选

- `upipe run -- build` 在临时 batchmode Editor 中执行构建预检或等待实际构建的 BuildReport。超时或取消时回收进程，保留构建 ID、最后状态和 Editor 日志。UPM 沿用 `0.6.0-2022.20`。

## [0.1.42] - 2026-11-27

- `upipe run` 启动临时 batchmode Editor 执行 `exec` 或 `test`，保留 Editor 日志、JSON 和退出码。超时、取消或失败会回收本次启动的进程。UPM 沿用 `0.6.0-2022.20`。

## [0.1.41] - 2026-11-27

- `upipe test` 支持按 Git / P4 版本变更选测、按用例精确重跑上次失败测试，以及写出 NUnit 3 XML。保留现有 `--json` 单信封和退出码。UPM 更新至 `0.6.0-2022.20`。

## [0.1.40] - 2026-11-27

- 后台自定义命令可在运行中写分级日志。`upipe job` 通过 `--log-after` 按序继续读取，并报告已淘汰的日志。保留 JSON 单信封、二进制 stdout 和退出码。UPM 更新至 `0.6.0-2022.19`。

## [0.1.39] - 2026-11-27

- 自定义命令可通过 `--stdin` 读取字节，通过 `--stdout` 写出字节。支持后台任务、取消、超时和 stderr 结构化日志。UPM 更新至 `0.6.0-2022.18`。

## [0.1.38] - 本地候选

- `profiler_overlaps` 按线程和帧区间查找已保存捕获中的 CPU 样本重叠，提供去重覆盖时长和原始样本位置。UPM 更新至 `0.6.0-2022.17`。

## [0.1.37] - 2026-11-27

- `asset-conflict` 只读比较 Git 或 P4 的三方 Prefab、Scene 快照，回传各节点、组件和字段的基线及双方值，并区分兼容变化、值冲突与删除修改冲突。

## [0.1.36] - 2026-11-27

- `asset-blame` 从 Git 或 P4 追溯 Prefab、Scene 的已序列化字段，报告最后修改的提交或 CL、作者、时间以及字段前后值。

## [0.1.35] - 2026-11-27

- `asset-summary` 为 Git 和 P4 快照生成 Markdown 或 JSON 评审摘要，汇总新增失效引用、资产增删移动、结构差异与间接影响。

## [0.1.34] - 2026-11-27

- `asset-check --at REV` 检查历史快照的缺失或无效元数据、重复 GUID 和无法解析的 Prefab、Scene 引用。
- `asset-impact --from OLD --to NEW` 或 `--at REV` 支持 Git 和 P4 快照，查找直接或间接受影响的 Prefab、Scene，并报告新增的失效引用。

## [0.1.33] - 2026-11-27

- `asset-refs --at REV GUID` 按 Git 提交或 P4 Changelist 查找 Prefab 和 Scene 中保存的 GUID 引用，并定位节点、组件及字段。

## [0.1.32] - 2026-11-27

- 继承差异支持材质槽和对象引用数组的扩容、缩容、清空和重排，按实际对象 File ID 和实例链比较本地引用。
- 直接比较 Prefab Variant 时显示新增或移除的局部节点及其在继承层级中的路径。

## [0.1.31] - 2026-11-27

- `asset-diff --include-inherited` 递归比较 Prefab 和 Scene 中嵌套实例的生效字段，应用逐层实例覆盖，并报告源 Prefab 移动、缺失及无法重建的覆盖。

## [0.1.30] - 2026-11-27

- `asset-guid` 从 Git 提交或已提交的 P4 changelist 查 Unity GUID，返回当时的资产路径和解析状态。
- `asset-diff` 只读比较 Prefab／Scene 文本，按节点、组件和字段呈现变化，并在各自版本中解析资源引用。本版沿用 UPM `0.6.0-2022.16`。

## [0.1.29] - 本地候选

- `upipe status` 报告 Editor 当前阶段、忙碌原因、Auto Refresh 和本次 Editor 会话的程序集加载次数。
- 写命令和后台任务提交丢失回包时，沿用退出码 `11`，在 `error.data.outcome` 返回 `unknown`，并停止自动重发。

## [0.1.28] - 本地候选

- 自定义命令可返回 `PipelineCommandResult` 或 `Task<PipelineCommandResult>`，显式回传成功值、结构化失败及分级日志。
- `exec` 与 `job` 支持 `--log-level` 和 `--log-format`，将命令日志写到 stderr。后台命令跨 `await` 仍能识别本次任务的取消请求。
- 后台 Editor 暂停 Play Mode 时，`eval` 的超时仍会按预算返回并释放命令队列。

## [0.1.27] - 本地候选

- `upipe test --detail full|failures|summary` 可选择测试结果明细，默认输出及测试退出码沿用现有契约。

## [0.1.26] - 本地候选

- `profiler_counters` 枚举本地捕获中记录的非 GPU 计数器，可按名称或类别查询帧区间统计和逐帧原始值。缺测帧和真实零值分别回传。
- `profiler_marker_info` 回传捕获中 marker 的原生类别、标志及元数据字段。

## [0.1.25] - 本地候选

- `commands` 支持按 tag 或包分组，`help --group` 可按 tag 查找或浏览。
- 项目 C# 代码可动态注册静态或绑定实例命令，并按名称或注册句柄撤销。

## [0.1.24] - 本地候选

- `eval` 和 `eval-file` 支持 `await`、只编译检查、原始行列诊断和协作式取消。

## [0.1.23] - 本地候选

- `upipe build` 在当前 Editor 校验并等待对应的 Player 构建结果，返回解析后的构建计划或报告。
- 显式指定的 Build Profile 无法使用时，构建会拒绝请求。`upipe dialog` 可在 Editor 主线程被弹窗阻塞时读回已识别的对话框。

## [0.1.22] - 本地候选

- `upipe help <name>` 从当前 Editor 或开发 Player 精确读取一条命令的参数及说明。
- 发布工作流从草稿发布验收原件，发布前检查主干 CI 和 SHA256，发布后回下载复核。

## [0.1.21] - 本地候选

- `profiler_threads` 枚举目标帧的线程。`profiler_rank_markers` 按帧区间和线程汇总 marker，可排除指定标记并定位原始样本。

## [0.1.20] - 本地候选

- `profiler_record_stop` 提前结束录制并保存已捕获的帧。重复停止返回本次保存结果，`profiler_cancel` 仍用于放弃录制。

## [0.1.19] - 本地候选

- `profiler_session` 打开并复用已保存的 .data 捕获。慢帧排序、帧内热点和 GC 调用栈可共用会话 ID。切换占用中的 Profiler 历史需确认，域重载后需重新打开。
- `profiler_summary` 汇总指定帧区间的 CPU 帧耗时、GC 分配、超预算比例和最慢帧。

## [0.1.18] - 本地候选

- `wait_start` 可等待后出现的场景组件和嵌套只读成员，支持值变化触发、同帧截图和暂停。
- `editor_quit` 默认保护未保存场景和 Prefab，支持显式保存或丢弃后退出。

## [0.1.17] - 本地候选

- `upipe test --mode all` 在同一次异步运行中执行 EditMode 和 PlayMode。EditMode 失败后仍执行 PlayMode，跨域重载保留并汇总结果。
- 测试保留结构化失败、取消、超时和零匹配语义。用 `--test-timeout` 设置两阶段共享的服务端预算。
- 序列化字段和 Prefab 字段支持 `enum_mode=value`、Flags 名称组合，以及向量、颜色和矩形的数组与逗号字符串输入。默认数字枚举仍用索引，非法输入不会保存部分字段。

## [0.1.16] - 本地候选

- `profiler_rank_frames` 按帧耗时或 GC 分配排序，`profiler_frame_paths` 按自身耗时列出指定帧和线程的样本及其父级标记。
- `profiler_record` 可选录制 `GC.Alloc` 调用栈，`profiler_gc_callstacks` 返回分配字节和 Unity 可解析的符号。录制结束后恢复原 Profiler 设置。
- `--player-path` 直连本机开发 Player，支持 `player_memory_snapshot` 在 Player 进程内写出内存快照。

## [0.1.15] - 本地候选

- 异步等待可读取指定组件的公开标量字段，在条件成立时同帧截图，并可查询、取消或在域重载后读取中断结果。
- 命令目录新增副作用信息。测试取消通过现有 JSON 信封返回退出码和结构化结果。
- Editor 在限制描述文件权限后发布实例信息，权限设置失败时拒绝发布。

## [0.1.14] - 本地候选

- Windows Editor 自动分配 `17800`–`17849`，避免与旧版通配监听端口重叠。CLI 按工程描述文件发现实例。
- 测试结果文件的读写串行化，轮询状态时可正常写入最终结果。

- Play Mode 后台运行、可取消的等待命令和 Editor / 开发 Player 回环监听。
- Console 分级计数、编译状态、原生日志补录、过期游标恢复和测试结果详情投影。
- Editor 窗口、Scene View、UI Toolkit 裁图和资产预览。支持按 Prefab 内路径读写字段。
- Editor 和开发 Player 的 Profiler 录制、离线帧分析及 Editor 内存快照。

## [0.1.13] - 本地候选

- `run_script` 失败和事务 `batch` 回滚时，CLI 退出 `20` 并保留命令明细。
- `upipe test` 检查未保存的场景。`--require-match` 要求测试筛选至少命中一项。
- Pipeline `0.6.0-2022.2` 的合成截图附带帧状态。`require_fresh_frame` 拒绝未确认帧。
- `upipe recompile` 读取编译结果的失败标记，并在未解决的编译错误下返回诊断。

## [0.1.12] - 2026-09-03

一轮全项目优化迭代：CI 门禁、发版可追溯性、大工程域重载容错、登记表/技能/规则文档的对称清理、pkg-install 安全删除、以及 `internal/commands` 测试覆盖率补齐；随后一轮代码评审修复：`plugin uninstall` 子命令转发、tag-push 发版自动化、v0.1.11 tag/CHANGELOG 核对、过时版本号注释、零星覆盖率洼地。

### Added

- **CI gofmt 门禁**：Build 之前新增 "Gofmt check" 步骤，`gofmt -l .` 非空即 fail——此前格式漂移（CRLF 行尾、struct tag 对齐）只能靠人工发现。
- **CI 三平台矩阵**：`macos-latest` 加入 windows/ubuntu 矩阵（v0.1.7 的盘符缺陷提醒我们跨平台盲区的代价）。
- **`upipe version` 携带构建溯源**：新增 `commit`（git commit hash）与 `buildDate`（构建时间），通过 `-ldflags -X ...Commit=/-X ...BuildDate=` 注入；未注入时输出 `"unknown"` 占位符而非空串。README 补充带版本信息的发版构建命令示例。
- **域重载退避梯环境变量覆盖**（`UPIPE_RELOAD_LADDER`）：逗号分隔的 Go duration 列表覆盖内置 0.2/0.5/1/2/5/10/30s 梯度，供域重载常态化超出 30s 上限的大型 P4 工程使用；值非法时 exit 2 快速失败，不静默回退默认梯度。`protocol` 包新增 `DefaultReloadLadder`/`SetReloadLadder`/`ParseLadder`（保持零 IO）；仅 `cli` 层读取该环境变量。
- **`upipe instances --prune`**：清理登记表（`~/.upipe/projects.txt`）里已失效的工程路径（端口文件不可读/损坏，或不可连且心跳过期）——判定基准与默认列表隐藏残留实例的"确定已死"门槛一致；活跃工程（哪怕当前不可连但心跳新鲜）保留。结果携带 `pruned`/`prunedCount`。
- **`upipe plugin-uninstall`**：`plugin install` 的对称卸载命令。技能目录移入同级 `<skills>-backup`（从不硬删，可随时找回，与 install 自身的备份策略一致），未安装的技能只报告不报错；`--remove-rules` 额外从 `~/.claude/CLAUDE.md` / `~/.codex/AGENTS.md` 剥离管理块（剥离前备份；若文档是纯为承载该块而创建，剥离后文档为空则整份删除）。`rules.go` 新增 `removeRulesDoc`。
- **`upipe pkg-install` removed 文件检测 + `--prune`**：`extractPlan` 新增 `Removed` 分类——已安装目标里存在、但当前 tgz 已不再包含的文件（上游改名/删除遗留）。默认只在结果里报告（`removed` + 提示用 `--prune`），从不擅自删除；显式传 `--prune` 才调用新增的 `deleteRemoved` 实际清理（逐文件最优努力，首个失败会报告但不阻断其余删除）。
- **`internal/commands` 测试覆盖率补齐**：新增 `exec_test.go`/`runtime_test.go`/`version_test.go`/`recompile_test.go` 及既有文件里的多组用例，补齐此前 0% 覆盖的纯函数（`coerceScalar`/`multiFlag`、`Runtime.Close`/`PortFileSource`/`ResolveProjectPath`/`PublicDescriptor`、`installedPkgVersion`、`findRepoRoot`/`listSkillDirs`/`userHomeDir`、`pollCommand`（经 `RecompileCommand` 驱动）、`readBlockLines`、`nullWriter.Write`、`firstNonEmpty`）；`internal/protocol` 新增 `client_methods_test.go`/`errors_test.go` 补齐 `Status`/`EditorStatus`/`ListCommands`/`ListCommandsFull`/`GetJob`/`Progress`/`TestStatus`/`ErrNoInstance`/`AsUpipeError` 的错误包装分支/`ProjectPortFile`。`internal/commands` 覆盖率 59.3%→67.2%，`internal/protocol` 71.6%→85.6%（保留：`cmd/upipe`、`scripts/*` 的 `main`/CLI 脚本入口函数不计——这些是外围开发工具，不属于核心 CLI contract）。
- **tag-push 触发的 GitHub Actions 发版工作流**（`.github/workflows/release.yml`）：推 `v*` tag 自动跑一遍 build/vet/test/gofmt 门禁，交叉编译 4 份二进制（windows-amd64、linux-amd64、darwin-amd64、darwin-arm64），`-ldflags` 注入真实 `Version`/`Commit`/`BuildDate`（而非手工敲命令），打包适配包 tgz（`go run ./package/build`），各产物附 `sha256sum`，最后用 `gh release create --verify-tag` 发布到对应 tag 的 GitHub Release——之前发版完全靠本地手动交叉编译 + 手动上传，README 里的命令示例也只是示范，并没有被任何自动化执行过。README 补充该自动化流程的说明，标注本地命令仅用于调试或应急发版。
- **`internal/cli` 覆盖率补齐**（顺手带上第 5 项）：新增 `app_internal_test.go`（白盒，package `cli`），补齐 `reorderForFlags`（`--` 终止符分支、未知 `name=value` 落回 positional 分支）与 `render`/`writeJSON`（非 `--json` 人类可读成功路径、`json.MarshalIndent` 失败分支）此前未覆盖的分支；`reorderForFlags` 80%→100%、`render` 63.2%→100%（`writeJSON` 停在 60%——唯一剩余分支是 `enc.Encode` 失败后的 `os.Exit`，进程内单测无法安全驱动，判定为可接受）。`internal/protocol` 新增 `TestClientSleepDefaultsToRealTimeSleepWhenUnset`，补上 `(*PipelineClient).sleep` 未注入 `Sleep`（生产默认路径）时的 `time.Sleep` 回退分支：50%→100%。

### Fixed

- **`internal/protocol/client.go` / `client_test.go` CRLF 行尾漂移**：与 `.gitattributes` 的 `eol=lf` 约定不符（`git check-attr` 确认），归一化为 LF。
- **`scripts/vendored-tests/main.go` gofmt 漂移**：`Wrote []string` 的 struct tag 注释错位，`gofmt -w` 修复。
- **`upipe plugin uninstall`（带空格）无法使用**：`PluginCommand` 的 flag 解析器只认字面量 `install`，遇到 `uninstall` 直接报 `unexpected argument uninstall` 退出，而带短横线的 `plugin-uninstall` 一直可用——两种拼法行为不对称。现在 `PluginCommand.Run` 在解析任何 flag 之前先检查 `args[0] == "uninstall"`，命中就转发给 `PluginUninstallCommand().Run`，行为与 `plugin-uninstall` 完全一致。Synopsis 同步补上 `uninstall` 子命令形态。回归：`TestPluginCommandForwardsUninstall`。
- **CHANGELOG.md 里 `## [0.1.11] - 2026-09-02` 标题在上一轮插入 `[Unreleased]` 段落时被误删**：`git diff` 显示该行被直接替换成了 `## [Unreleased]`，导致 0.1.11 原有的 `### Added`/`### Fixed` 内容失去自己的版本标题、悄悄并入 Unreleased 段落下。现已补回该标题，核对 tag（`v0.1.11` 已存在于 `origin`，指向 `19e86cf`，对应的 GitHub Release 也已发布）与 CHANGELOG 内容一致。
- **`internal/commands/version.go` 过时的示例版本号注释**：doc comment 里 `-ldflags -X ...Version=v0.1.4` 的示例还停在多个版本以前，随本次发版更新为 `v0.1.12`。
- **macOS/Windows CI 首跑暴露两处测试路径比较缺陷**：`os.Getwd` 返回的路径拼写可能与 `t.TempDir()` 不同——macOS 上是符号链接解析（`/var` → `/private/var`），Windows runner 上是 8.3 短名（`C:\Users\RUNNER~1` vs `runneradmin`；本地用户名短无别名故从未暴露）——`TestFindRepoRootWalksUpToHarnessSkills` / `TestResolveProjectPathFindsFromCwd` 的字符串比较在对应平台必失败（生产代码行为正确，纯测试断言问题）。改用 `os.SameFile` 按文件系统同一性断言，三平台免疫。
- **`cmd/upipe` 从未入库**（发版工作流首跑暴露）：`.gitignore` 的裸 `upipe` 模式在任意层级匹配同名目录，自首个提交起就把 `cmd/upipe` 源码树整个屏蔽——本地磁盘有文件所以构建正常，fresh clone 却没有 main 包。模式改为根锚定（`/upipe`、`/upipe-*`），`cmd/upipe/main.go` 入库。

## [0.1.11] - 2026-09-02

### Added

- **适配包 0.6.0-2022.1**：vendor 官方 `com.unity.pipeline` 0.6.0-exp.1（rev `27af91a9`）。留下 `batch` / `run_script` / `commandLine`+`argv` / 瘦信封 serializer / ArgProblem / Runtime Pipeline settings。第一轮不裁 IlInterpreter 树（Runtime/Editor asmdef 引用，编译门需要），也不接官方 `unity mcp`。
- **`PipelineAnalytics` 2022 stub**：Unity 6 `IAnalytic`/`AnalyticInfo` 在 2022.3 编译失败；`#else` 空操作，调用点保留。隔离工程 2022.3.23f1 编译门通过。
- **upipe 默认 `"verbose": true`**：对抗 0.6 瘦信封丢掉 `command`/`executedAt`。回归：`TestExecSendsVerboseTrue`。
- **`upipe eval` / `eval-file --job`**：长 eval 可分离，不经过 `execSimple`（避免漏到 recompile/audit/test）。
- **`upipe audit --categories` / `--output`**：透传包参数（此前固定空 `{}`）。
- **SKILL §4.5**：detached job 主路径（提交 / 等待 / 取消 / progress）；PROTOCOL.md 对齐 `canceled` 与 cancel `id`。

### Fixed

- **`upipe job-cancel` 请求体字段**（正确性）：服务端 `HandleJobCancelRequest` 只读 JSON `id`，客户端此前发 `jobId` → 400。现在双写 `id`（权威）+ `jobId`（兼容），返回 `JobResponse`。回归：`TestCancelJobBodyUsesId` / `TestJobCancelSendsIdNotJobId`。
- **job 取消终态与退出码 22**：包状态是美式 `canceled`，CLI 只等英式 `cancelled` 且 Poll 把 TerminalFail 一律映成 exit 20——取消会空转到 timeout（21）。新增 `PollConfig.TerminalCancel` → `ErrJobCancelled`（22）；`failed` 仍 20。回归：`TestJobCanceledAmericanSpellingExits22` / `TestJobCancelledBritishSpellingAlsoExits22` / `TestJobFailedStillExits20`。
- **未设 `--timeout` 时同步 exec 被服务端 60s 掐断**：body 省略 timeout 会落到 `CommandExecutionRequest.Timeout ?? 60000`，客户端 round-trip 却是 10min。现在未指定也发送 10 分钟（`DefaultRoundTripTimeout`）。回归：`TestExecSendsDefaultTimeoutWhenUnset`。
- **0.6 vendor 冲掉演进层测试代码（3 处恢复 + 1 处隔离修复）**：上游 0.6 重写 Tests 文件时丢掉本仓 0.5.x 的演进层用例辅助——`ComponentCommandsTests` 的 `TokenHolderBehaviour`（token 字段豁免回归）、`SceneCommandsTests` 的 `MarkActiveSceneDirty()` 与 `RemoveSceneFromBuild(confirm: true)`；编译门 vendored-tests 首轮即暴露。另补 `SceneCommandsTests` SetUp 脏场景丢弃（batch/component 套件留下的脏场景会让 create_scene 守门级联拒绝后续全部用例）。回归实测：BatchCommandTests 28/28（含事务回滚族）、CommandLineBinder/Tokenizer 82/82、CommandsTests 组合 63 通过/0 失败/4 URP 跳过（编译门工程无 URP，预期）。

## [0.1.10] - 2026-08-26

### Fixed

- **守门文档与 0.5.2 行为全面同步**（工作流研究 14 代理 / 对抗验证 8 条漂移全存活）：scenes.md/prefabs.md 补齐 5 个守门命令的 confirm 记载与恢复路径（此前 agent 按文档调用必被拒一次且无恢复指引）；materials.md 记载 token 接缝边界；SKILL.md §0.5 守门表扩列 + 退出码补 22/50 + tgz 示例占位符；RECIPES §2 扩列 + 新增拒绝消息签名表（消息特征→守门→恢复动作）。

### Added

- **技能触发面双语化**：SKILL.md description 补齐生产高频任务词（prefab/场景/序列化资产/烘焙/build/截图/jobs）+ 中文触发短语——消除 AI Mana 中文环境漏触发导致的裸探索。
- **消除包内旧技能冲突源**：`package/com.unity.pipeline/.claude/skills` 此前是上游原件（描述闭源 unity CLI 契约，与正版技能在包目录 session 实际竞争）——现为同步副本，`skill_sync_test.go` 锁定一致。
- **RECIPES 新配方**：脏场景恢复流、安全覆盖三步配方、批量 confirm 三档语义、detached jobs（§5.5）、settling + test 轮询判据（§5.6）。
- **发现配方**：`upipe commands --full --query <name>` 单往返直取 schema（命令发现 3 跳→2 跳），替换指向不存在章节的死链。

## [0.1.9] - 2026-08-26

### Fixed

- **共享 flag 预解析的 stderr 噪声泄漏**：`upipe pkg-install -source x.tgz` 这类携带子命令专属 flag 的调用，会先打印 `flag provided but not defined: -source` + usage 再正常执行成功——cli.Main 的共享 flag 预解析是 best-effort（子命令自己的解析才是权威），其 flagset 现在静默（`io.Discard`），单/双横线形式均零噪声。回归锁定：`TestSharedFlagPrepassSilentForSubcommandFlags`。

## [0.1.8] - 2026-08-26

### Fixed

- **test_status 陈旧结果**（包，正确性）：`run_tests` 异步状态文件此前只在完成时写——运行未启动成功（如主线程派发超时）时，上一次运行的 COMPLETED 文件残留磁盘，后续每次 `test_status` 轮询都把旧结果当本次返回（实测三个不同 filter 返回同一份数据）。现在启动命令同时原子写入 `status=running`，轮询者只能观察本次运行的生命周期；`CheckForPendingTests` 改为读内容判断（running 文件在 play-mode 域重载后正确重挂 collector）。真机验证：三个 filter 分别返回 9/15/19 且全绿，行为在 domain reload 后保持。
- **`create_prefab_variant` 覆盖守门缺失**（包，深度评审 P1）：与 create_prefab 同构的拒绝守门（已存在资产默认拒绝，需 confirm=true），此前 confirm 为纯占位而 SaveAsPrefabAsset 静默覆盖任意已存在路径。

### Added

- **场景族写面守门**（包）：`open_scene`/`create_scene` 非 additive 模式在有未保存修改时拒绝（提示先 save_scene 或 confirm=true——脚本化 Single 模式直接丢弃编辑且不可恢复）；`create_scene` 对已存在场景资产默认拒绝覆盖；`remove_scene_from_build` 需 confirm（build list 变更立即落盘且场景索引加载会静默坏）。SceneCommandsTests 24/24（含 7 个新守门用例），真机 2022.3 验证。
- **vendored-tests harness**（`scripts/vendored-tests`）：把 vendored 测试子集搭进任意 Unity 2022.3 工程的可重复工具（--setup/--teardown，manifest 追踪精确还原）——无 Unity 许可 CI 的替代验证链路。
- **CI 双平台矩阵**：windows-latest 加入（开发/发版平台此前反而不在 CI；v0.1.7 盘符缺陷正是单平台盲区所致）。
- **契约锁定测试**：退出码契约（skill §0 的 10/11/12/13/20 快照）、版本三源（package.json ↔ VendoredPkgRef ↔ dist tgz 名）、pkg-install 包装层（P4 只读门/dry-run/注册挂点）、tgz 构建布局（含 CLAUDE.md/CODEOWNERS/.claude 剔除）。
- **patch 快照双层治理**：`patches/0002-evolution.patch`（演进层）+ `patches_sync_test.go` 漂移守门（vendored 漂移出 patch 登记即 fail build）；ADAPTATION-2022.md 记录兼容层/演进层两类升级策略。

## [0.1.7] - 2026-08-26

### Fixed

- **`--timeout` 单位矛盾**（正确性）：请求体 `timeout` 由按秒发送改为按毫秒发送——服务端按毫秒消费（`CommandExecutionRequest.Timeout` → `dispatcherTimeoutMs`），此前 `--timeout 60s` 实际只给主线程 60ms 预算。`docs/PROTOCOL.md` 同步固化毫秒契约。回归锁定：`TestExecSendsTimeoutInMillis`。
- **`DefaultTimeout` 从未生效**：未设 `--timeout` 时现在真正应用 10 分钟预算作为 round-trip 上限（`protocol.DefaultRoundTripTimeout`，不依赖 options 包），不再退回 transport 默认 120s——长 eval/构建不再被静默掐断并误报为连接错误。回归锁定：`TestExecAppliesDefaultRoundTripTimeout`。
- **重试梯耗尽丢失 busy 语义**：梯耗尽时按最后错误类型传播——持续 busy（503/429）保持 exit 13（可重试），仅连接类错误才是 exit 11；此前 ~49s 队列满被误报为 "editor unreachable"，agent 走错恢复路径。回归锁定：`TestReloadTolerantExhaustionPropagatesBusy`。
- **`ErrBusy` 丢弃服务端信封**：503/429 响应 body 现以 `json.RawMessage` 进入 `error.data`，agent 可读到 settling/队列详情。回归锁定：`TestErrBusyCarriesServerEnvelope`。
- **`create_prefab` 静默覆盖已存在资产**（包，破坏性安全修正）：目标 `.prefab` 已存在时默认拒绝（`ArgumentException`，消息指明需 `confirm=true`）——资产覆盖不可 Undo，此前同路径二次保存直接 `SaveAsPrefabAssetAndConnect` 覆盖。回归锁定：`CreatePrefab_ExistingPath_RefusesWithoutConfirm` / `CreatePrefab_ExistingPath_WithConfirm_Overwrites`（ViaClient + CommandDirect，SGAME 2022.3 实测）。
- **`save_prefab_contents` confirm 参数描述与行为不符**（包，文档性）：描述暗示 false 时拒绝重写，实际从不消费——改为与其余命令一致的 "Reserved for parity" 措辞（重写已被 authoring root 约束）。

### Added

- **`upipe eval` / `eval-file` 新增 `--eval-timeout <毫秒>`**：直接透传服务端命令级超时（默认服务端 5000ms），消灭长 eval 必须绕道 `upipe exec eval --set timeout=<ms>` 的暗道；越界值（<0 或 >24h）客户端 exit 2 快速失败。独立命名是因为共享 `--timeout` 是 Go duration（`30s`/`2m`）语义且同时驱动 round-trip 预算。
- **CI（GitHub Actions）**：`.github/workflows/ci.yml`——push/PR main 触发 `go build/vet/test ./...` 全量（layering 与 recipes 同步锁定测试自动纳入）。C# 侧（package/com.unity.pipeline）因无 Unity 许可暂无法 runner 编译，注释标注待 Unity GameCI 接入。
- **CLI 自解释**：顶层 `upipe --help` 打印完整命令表；子命令 `--help` 输出真实用法与 flag 列表（此前只有一行 `flag: help requested`）。
- **`commands --query` 生效**：客户端按 name/描述子串过滤（compact 与 `--full` 模式均支持，未知字段原样保留），删除"解析后即弃"的 M2 注释。
- **实例登记成真**：任意命令成功执行后 best-effort 登记 `~/.upipe/projects.txt`（带去重）——`upipe instances` 的 hint 文案此前声称"跑一次即登记"但唯一调用点在 pkg-install，现在文案与实现一致。
- **prefab 命令族 confirm 守门**（包）：7 个命令统一补 `confirm` 参数——`create_prefab` 为覆盖守门（见上），其余 6 个（instantiate/variant/apply/revert/unpack/save_prefab_contents）为 parity 声明（场景侧可单步 Undo 或已受 authoring root 约束），参数面与 material 族对齐。
- **legacy token 回显收敛到管道接缝统一剥离**（包）：`BasePipelineServer.ExecuteCommandByName` 入口与 `ExtractCommandParameters` 字典参数两级剥离 `"token"` 键（unity-tools 血统客户端会把 auth token 回显进参数对象），删除 `set_material_properties` / `set_import_settings` 内 3 处逐命令 workaround。回归锁定：`Set_ViaClient_TokenKeyInProperties_IsStrippedAtPipelineSeam`。
- **`[CliArg(ArbitraryKeys = true)]` 逃生口**（包）：键来自用户命名空间的字典参数豁免接缝剥离——`set_component_properties.properties`（任意组件序列化字段名）与 `set_serialized_field.value` 已声明，用户组件上名为 `token` 的字段不再被静默丢弃；schema 固定字典（material/import settings）保持默认剥离。回归锁定：`SetComponentProperties_ViaClient_TokenKey_IsPreservedForArbitraryKeys`。

### Removed

- 死 flag `--verbose`：注册时承诺 "human progress notes on stderr" 但全仓无消费者，直接删除。

## [0.1.6] - 2026-08-25

### Added

- **`docs/RECIPES.md`**：agent 实测配方（SGAME 2022 生产工程验证）——回包判据字段表（eval 返回值在 `data.result.result`、层级树在 `result.roots`、find_gameobjects 结果在 `gameObjects`）、写面三种守门模式判据、eval 禁忌（System.Tuple 冲突 / `\n` 转义链断裂 / 2022 无 GetMonoBehavioursWithMissingScriptGUID）、LoadPrefabContents 只读拆解模板、missing script 精确定位配方、820 prefab 双轨普查策略（本地 YAML 全量 + eval 抽查权威）、Lua 字节码拼接加载对废弃反推的限制。
- `unity-pipeline` SKILL.md 新增 §0.5：回包值字段映射与写面守门速查（exit 0 ≠ 业务成功），链接 RECIPES.md。
- 场景对象写命令参数表补全（源码核对）：`rename_gameobject` 用 `target`+`name`、`set_transform` 坐标为 float 数组 `[x,y,z]`；`target` 裸字符串的六种解析优先级（globalId/assetPath/guid/instanceId/整数/hierarchyPath）。
- **技能自包含**：RECIPES.md 打包为 `harness/skills/unity-pipeline/references/RECIPES.md` 随插件分发；新增 `recipes_sync_test.go` 锁定权威版与分发副本一致，编辑 `docs/RECIPES.md` 后未重新打包会 fail build。

### Fixed

- 勘误（文档）：hierarchy path 解析"失败"根因是 **Git Bash MSYS 路径改写**（`/Name` → `C:/Program Files/Git/Name`），非包 bug——`MSYS_NO_PATHCONV=1` 或 `//Name` 即可；SKILL.md Gotchas 与 RECIPES.md §4.2 已记录。
- 勘误（文档）：`find_gameobjects` 按 name 过滤工作正常——此前误报"未命中"是调用方读错回包字段（正确字段 `gameObjects`，已入 §1 判据表）。

## [0.1.5] - 2026-08-25

### Added

- **`upipe instances`**：列出本机全部运行中的 pipeline 实例（工程名/路径/Unity 版本/端口/PID/心跳/TCP 可达性）。实例登记表在 `~/.upipe/projects.txt`（`pkg-install` 成功时自动登记，不落工程内配置）；存活判定以 TCP 探活为准、心跳龄为参考（空闲编辑器不刷心跳但端口可达，仍算在线）；`--all` 额外显示疑似残留（端口关闭且心跳过期的旧端口文件）。
- **`upipe plugin install --upgrade-rules`**：规则模板升级从「手动删块 × 双侧重跑」收敛为一条命令——与最新模板渲染做 hash 比对（一致跳过），整块替换前自动备份，旧块中用户自定义的行逐行列出提醒重新应用（不静默合并），**白名单/depot 配置自动保留**不被重置为 pipeline-only 默认；与 `--apply-rules` 互斥。
- README 新增「升级 upipe」节：`gh release download` 单鉴权面升级路径（含回滚与 SHA256 校验）。

### Fixed

- `instances` 判定修正：TCP 可达优先于 30s 心跳阈值（首版实现按心跳判定会把空闲编辑器误判为离线——实测 SGAME 编辑器空闲 2h 仍在线）。

### Tests

- registry 登记去重/容错单测；upgrade 全生命周期（missing-block/up-to-date/upgraded+备份+自定义行报告/dry-run 不落盘）与白名单保留单测；假 HOME 端到端验证（初装→模板变更→dry-run 预览→升级→白名单保留+新内容落盘+备份存在）。

## [0.1.4] - 2026-08-25

### Added

- **`upipe version`**：自报 CLI 版本（`-ldflags` 构建注入）与 vendored 适配包版本；发版产物新增 `upipe.exe.sha256` 伴随文件（此前只有 tgz 有）。
- **`scripts/import-from-p4`**：P4 工程紧急热修反向通道——只读 diff 工程内包与仓库 vendored 树（M/A/D 清单 + 小型行级 diff 提示），永不调 p4、永不写盘、永不 commit；对 SGAME 工程实测输出与已知状态精确吻合（94 meta + 3 签名文件差异）。

### Fixed

- **`--timeout` 打通客户端 HTTP 超时**：此前只映射进请求体，transport 层硬编码 120s round-trip 上限会把超 2 分钟的 eval（构建/烘焙/批量资产处理）在客户端掐断并误报为连接错误；现在 `--timeout` 同时驱动服务端命令超时与客户端 round-trip deadline（+30s 余量，上限对齐服务端 24h）。
- **tar 路径穿越防护**：`pkg-install` 的 tar 条目名此前仅 TrimPrefix 无逃逸检查，恶意/畸形 tgz 理论上可写任意路径；现在拒绝绝对路径、`..` 引用与 Windows 盘符条目。

### Changed

- `pkg-status` 的 vendoredRef 由硬编码字符串改为单一常量源（`commands.VendoredPkgRef`），包版本升级不再需要手动同步两处。
- 文档-代码落差清理：MIGRATION.md 的 daemon 条目改口「未实现」（UPIPE_DAEMON 从未在代码中留位）；`import-from-p4.py`（规划中）替换为已实现的 Go 工具。

### Tests

- `internal/transport`：长超时请求不被 120s 裁剪、短超时正确失败、24h 上限钳制、零超时回退默认——回归锁定 timeout 修复。
- `internal/commands`：`pkg-install` 写盘路径（tar 分类/穿越拒绝/畸形输入/apply 幂等）与 `plugin install` 写盘路径（备份落 skills 目录外、SHA256 校验、重装落新内容）——全仓唯二文件系统写副作用命令从零测试到全覆盖。

## [0.1.3] - 2026-08-25

### Added

- **`upipe plugin install --apply-rules`**：装技能的同时把路由规则模板自动追加进全局 harness 文档（`~/.claude/CLAUDE.md` / `~/.codex/AGENTS.md`），替代此前"AI 读懂 README 再手动贴模板"的非确定性步骤。本机路径占位符自动填充；`--co-use-whitelist` / `--co-use-depot` 可选参数缺省时写入 pipeline-only 安全默认；追加内容用 `unity-pipe:rules` 注释标记包裹，重复执行幂等跳过；已有文档改前自动备份（`.upipe-bak-<时间戳>`）。
- README 安装提示词第 3/4 步合并为一条 `--apply-rules` 命令；手动安装与 `harness/rules/README.md` 同步更新。

## [0.1.2] - 2026-08-25

### Added

- **全局路由规则模板**（`harness/rules/`）：`claude.md` / `agents.md` 两份可直接粘贴的规则段（对应 `~/.claude/CLAUDE.md §13` 与 `~/.codex/AGENTS.md 6.4`），关闭「skills 装了但规则没落地」的部署缺口；`plugin install` 完成后输出 rules 模板路径与粘贴指引。
- `docs/ARCHITECTURE.md`：架构内容从 README 拆出独立成篇。

### Changed

- **README 重构为新手手册**：价值主张先行、Release 优先安装、新增「和你的 AI 对话」示例与术语表；抽象链路图替换为一段可直接复制的 **AI 安装提示词**，手动安装降级为故障排查细节；冒烟测试提示词与对话示例可视化为可复制块。
- 视觉标识刷新：SVG logo 与自定义徽章条（亮/暗双主题）、静态 SVG 架构图（去掉 GitHub mermaid 视图外壳）。

### Fixed

- `test` 判定改按 summary 计数器（`passed`/`failed`/`skipped`）裁决异步测试结果，不再依赖部分场景缺失的 `success` 布尔字段——此前通过的测试可能被误判为失败。

### Added

- 上述误判场景的回归测试（httptest mock 端到端）。
- `docs/PROTOCOL.md` 补充协议陷阱：`run_tests` 响应 #5 缺 `success` 字段、#6 新建 `.cs` 需先 `AssetDatabase.Refresh()` 触发导入。

## [0.1.0] - 2026-08-25

首个可用版本：Go 薄客户端 CLI + Unity 2022 适配包分发 + 双 harness 技能包。

### Added

- **CLI 核心**（`upipe`）：`status` / `commands` / `exec` 直通编辑器 `com.unity.pipeline` HTTP API；纯 Go 标准库，零第三方依赖，单二进制。
- **完整命令面**：`eval` / `eval-file` / `recompile` / `test` / `audit` 异步轮询封装，`job` 分离模式，`progress`，`pkg-status` / `pkg-install`（diff 计划安装，P4 只读目标拒绝），`plugin install`。
- **退出码契约**：10/11/12/13/20/21/22/30/50 稳定语义，`--json` 单信封 `{"ok", "error", "data"}`，stdout 恒可 `| jq`。
- **域重载跟随**：重试梯每轮重读端口文件，自动跟随编辑器重载后的端口/token 重写。
- **Unity 2022 适配包** `0.5.0-2022.1`：基于官方 `0.5.0-exp.1`（upstream revision `17df0ac8`），9 文件适配 2022.3；semver 预发布段 `2022.1 > exp.1` 防 registry 误覆盖；`go run ./package/build` 产出 tgz + SHA256。
- **Harness 插件包**：`unity-pipeline` / `unity-router` / `unity-mcp-bridge` 三技能，一条命令安装到 AI Mana 与 Codex 双侧，旧版自动 SHA256 备份。
- **分层强制**：`layering_test.go`（go/parser import lint）强制 `cli → commands → protocol ← transport` 单向依赖；`protocol` 层零 IO，为移植边界。
- **文档**：`docs/PROTOCOL.md`（HTTP 协议实测参考）、`docs/MIGRATION.md`（自 rocwood / 官方 CLI 迁移）、`package/ADAPTATION-2022.md`（适配全记录）。

[Unreleased]: https://github.com/Kayungko/unity-pipe/compare/v0.1.12...HEAD
[0.1.12]: https://github.com/Kayungko/unity-pipe/compare/v0.1.11...v0.1.12
[0.1.11]: https://github.com/Kayungko/unity-pipe/compare/v0.1.10...v0.1.11
[0.1.10]: https://github.com/Kayungko/unity-pipe/compare/v0.1.9...v0.1.10
[0.1.9]: https://github.com/Kayungko/unity-pipe/compare/v0.1.8...v0.1.9
[0.1.8]: https://github.com/Kayungko/unity-pipe/compare/v0.1.7...v0.1.8
[0.1.7]: https://github.com/Kayungko/unity-pipe/compare/v0.1.6...v0.1.7
[0.1.6]: https://github.com/Kayungko/unity-pipe/compare/v0.1.5...v0.1.6
[0.1.5]: https://github.com/Kayungko/unity-pipe/compare/v0.1.4...v0.1.5
[0.1.4]: https://github.com/Kayungko/unity-pipe/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/Kayungko/unity-pipe/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/Kayungko/unity-pipe/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/Kayungko/unity-pipe/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/Kayungko/unity-pipe/releases/tag/v0.1.0
