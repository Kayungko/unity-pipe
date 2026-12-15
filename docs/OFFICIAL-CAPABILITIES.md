# 官方能力对照与回移取舍

以 [unity-pipe v1.0.0](https://github.com/Kayungko/unity-pipe/releases/tag/v1.0.0) 为本地基线，目标环境为 Windows x64、Unity 2022.3.23f1。优先让 AI 在大型场景和嵌套 Prefab 中少读无关数据、准确定位、验证修改。里程碑和验收用例见[版本开发计划](RELEASE-PLAN.md)。

## 对照方法

- **官方包**　按 [Unity 包注册表](https://packages.unity.com/com.unity.pipeline) 的分发信息下载 [1.0.1](https://download.packages.unity.com/com.unity.pipeline/-/com.unity.pipeline-1.0.1.tgz) 和 [1.1.0](https://download.packages.unity.com/com.unity.pipeline/-/com.unity.pipeline-1.1.0.tgz)，校验注册表 SHA-1，分别为 `c0af79690db1fdbc7076658c338a320f40a3b41d` 和 `5d81101b72287fa047ebad31da47575e02b92568`。两包的 Unity 最低版本均为 6000.0。依据包内 `CHANGELOG.md`、`Documentation~/commands/*.md` 及相关实现评估，未在 Unity 2022 安装官方包。
- **统计口径**　按命令文档中以反引号标出的三级标题统计。1.0.1 为 206 条，去重后 205 条。1.1.0 为 217 条，去重后 216 条，`script eval` 同时出现在 runtime 和 scripts。两版相差 12 个新增标题，旧标题 `diagnostics report_evals` 不再单列。标题变化不能证明接口被移除。
- **本地**　正式版回装时的 `upipe commands --json` 在隔离 Editor 返回 188 条。下表列出代表性入口，另列 CLI、Player 或特定依赖。命令按工作流分组，不能用 188 除以 216 计算对齐率。已有入口只说明可复用，参数、失败行为和引擎版本仍需分项验收。
- **官方 CLI**　[命令参考](https://docs.unity.com/en-us/unity-cli/reference/editor-project-commands)、[11 月更新](https://docs.unity.com/en-us/unity-cli/release-notes/2026/november)和 [12 月更新](https://docs.unity.com/en-us/unity-cli/release-notes/2026/december)独立于 UPM 包版本。CLI 1.3.0 的 Skill 状态提示可借鉴。网页中要求其他预览包、特定授权或更新引擎的功能不计入 1.1.0 包的现有能力。

## 22 个官方命令主题

首列为 1.1.0 包内文档文件名和标题数。优先级按对实际操作的影响排序，前两组先解决定位和写入问题。

| 主题（条） | v1.0.0 可复用入口 | 差异与取舍 |
| --- | --- | --- |
| scenes（10） | `get_scene_hierarchy`、`list_open_scenes`、`save_scene`、`save_all` | **v1.1 首项**。支持按场景节点或 Prefab 取子树、限深、略去组件。`save_all` 面向场景，不能替代官方 `editor save_project` 的资产与项目设置保存。 |
| gameobjects-and-components（14） | `find_gameobjects`、`get_component_properties`、`set_component_properties`、`set_parent` | **v1.1**。从候选定位到读写需保留同名节点、重复组件的区分信息，重载后重新确认目标。 |
| prefabs（7） | `create_prefab_variant`、`save_prefab_contents`、`set_prefab_serialized_field`、`apply_prefab_overrides` | **v1.1**。已有单字段写入。补同一源 Prefab 多字段预检、一次保存和重载核对，区分实例覆盖与嵌套源。 |
| scripts（6） | `create_script`、`attach_script`、`get_serialized_fields`、`set_serialized_field`、`run_script` | **v1.1**。让字段读取结果能直接用于选择目标并校验原值，减少为普通字段拼临时 C# 的需要。 |
| batch（1） | `batch` | **v1.1**。官方事务限制在只读和明确可撤销的操作。不能从 Editor Undo 推断所有资产写入可回滚，先限定同一目标的修改范围。 |
| navigation（3） | `search`、`get_selection`、`set_selection` | **v1.1**。保留现有选择能力。只读查询无需切换用户当前选中项。 |
| assets-and-files（13） | `find_assets`、`import_asset`、`get_import_settings`、`set_import_settings` | 按需补独立 `asset refresh`、导入器类型检查和 Sprite 切片元数据。导入单个资产与全工程刷新分开。可选 glTFast 预览另评估。 |
| project-settings（20） | `get_player_settings`、`set_quality_settings`、`get_runtime_pipeline_settings` | 评估显式保存和脏状态查询。保持现有设置命令的持久化行为，避免顺带保存未授权内容。 |
| capture（5） | `capture_game_view`、`capture_scene_view`、`capture_editor_window`、`capture_editor_element`，Player 另有 UI Toolkit 的 `capture_runtime_element` | **v1.2**。已有图像采集。重点是多状态、分辨率、区域和帧之间的对应关系及可复核报告。 |
| materials（4） | `list_shaders`、`get_shader_properties`、`get_material_properties`、`set_material_properties` | **v1.2**。沿用参数读写和替换预览，核对材质修改造成的局部视觉差异。 |
| animation（14） | `set_animation_curve`、`add_animator_state`、`add_timeline_clip` | **v1.2**。复用动画与 Timeline 编辑，在相同采样时点验证不同状态，避免比较错帧。 |
| runtime（17） | `runtime_query`、`runtime_interact`、`simulate_pointer`，Player 另有 `runtime_status`、`hotreload_status` | **v1.3**。在已有操作和等待上记录关键状态变化，关联场景切换、日志和失败前后的帧。 |
| editor-lifecycle-and-observability（17） | `editor_status`、`list_open_scenes`、`audit`、`report_evals`、`set_autotick` | 先补 Skill 版本指引。**v1.3** 评估官方 `diagnostics command_log`、焦点和脏状态，区分脚本记录与全命令记录。Bug Reporter 参数优先级低。 |
| pipeline（2） | CLI `upipe commands` 对应官方 `pipeline list_commands`，耗时操作各有状态查询 | 先保证入口能发现真实参数和执行端。后续把进度与原操作 ID 对应，避免调用方反复试探。 |
| wait（3） | `wait_start`、`wait_status`、`wait_cancel`，CLI `wait ready`、`wait test` | **v1.4**。保留等待和取消。断连后按原 ID 续查，拿不到结果时区分超时、未知和明确失败。 |
| package-manager（6） | `package_list`、`package_search`、`package_add`、`package_remove`、`package_resolve`、`package_status` | **v1.4**。对照官方等待包操作和域重载的行为，实测命令完成后能否立即执行下一步。 |
| build-and-compilation（18） | `build`、`build_status`、`recompile`、`run_tests`，CLI 双模式测试、NUnit 及命名构建配置 | **v1.4**。评估 `build export_status` 的完整构建报告。2022 的命名配置单独验收，不能当作 Unity 6 原生 Build Profile。 |
| baking（17） | `bake_lighting`、`bake_navmesh_surfaces`、`bake_occlusion_culling` 及状态、取消 | 现有入口优先复用。若长任务需要接续，再验收中断、取消和状态查询。 |
| profiling-and-memory（14） | `profiler_record`、`profiler_rank_frames`、`profiler_frame_paths`、`profiler_gc_callstacks`、`memory_snapshot` | **v1.5**。借鉴停帧限时和录制期间自动更新，先验证 CPU、GC 和内存对照。GPU 暂缓。 |
| multiplayer-play-mode（11） | 本地可分别连接 Editor 和 Player | 暂缓。多实例连接不能替代官方场景编排、玩家增删和分配角色。 |
| multiplayer-roles（10） | 已有通用组件和构建设置入口 | 暂缓。对象、组件和构建角色需要对应引擎及包支持，先确认 2022 可行性。 |
| terrain（5） | 未确认同等入口 | 暂缓。官方地形测量、局部快照及恢复要求 Unity 7000.0.0a12 或更新版本。 |

## 第一轮为什么选层级查询

[当前场景查询](../package/com.unity.pipeline/Editor/Commands/Scenes/SceneCommands.cs)只能指定已打开的场景路径，递归访问全部节点并逐个读取组件。AI 想确认一个弹窗下的按钮时，整棵场景树都会进入回包。先返回一层节点和可继续展开的子节点数，再按需读取组件，可以直接测量返回节点数和 JSON 字节数。这项改进不依赖 Git、P4 或游戏工程。官方 1.1.0 在原有 `scene get_hierarchy` 上增加 `root`、`depth` 和 `include-components`，只比较命令名称会漏掉这一差距。

[对象解析](../package/com.unity.pipeline/Editor/Authoring/ObjectResolver.cs)、[Prefab 编辑](../package/com.unity.pipeline/Editor/Commands/Prefabs/PrefabCommands.cs)及[批处理](../package/com.unity.pipeline/Editor/Commands/Batch/BatchCommand.cs)已有各自的目标和保存规则。局部查询来自官方接口。歧义时列候选、写前校验旧值、写后重载和跨帧诊断是本项目的工作流目标，单独验收。

## AI 使用与分发

- **新会话找不到入口**。先对齐[随包 Skill](../harness/skills/unity-pipeline/SKILL.md)和外部分发版的版本说明、可用命令与示例，验证升级保留本地配置。后续参考官方 `editor skill_info` 和 CLI 的版本提示，能发现旧包和本地修改即可。
- **用错执行端**。示例应先用目标实例的命令目录确认能力，再选择 Editor、Play Mode 或开发 Player。旧 UPM 没有新参数时给出可执行的降级步骤。
- **导出成功被误读为业务成功**。离线报告同时检查导出状态、原序列退出码、失败步骤和截图校验结果。记录结果未知的写操作，避免为了补证而重放。
- **部署范围**。官方新版无界面 CI 对引擎、运行环境和授权有额外要求。继续维护已验证的 Windows batchmode 路线。云端预览、云构建和专用运行环境不作为 v1.1 前置项。
