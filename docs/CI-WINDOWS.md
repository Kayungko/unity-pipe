# Windows Runner CI

将 [模板](../examples/ci/unity-windows.yml) 复制到 Unity 项目仓库的 `.github/workflows/unity-windows.yml`，将 [同一运行脚本](../scripts/run-unity-ci.ps1) 复制到 `scripts/run-unity-ci.ps1`。

模板通过 `workflow_dispatch` 手动运行，在带 `unity-2022` 标签的 Windows x64 自托管 Runner 上使用 PowerShell 7.4 或更高版本。Runner 需装好 Unity 2022.3.23f1、Windows 构建模块和 upipe，并能以 Runner 账户启动已授权的 Editor。Unity 项目需装好 Pipeline 包。请在 Runner 上构建你信任的仓库和引用。

在 GitHub 仓库变量中配置：

- `UNITY_EXE` 指向 Runner 上的 `Unity.exe` 绝对路径。
- `UPIPE_EXE` 指向 Runner 上的 `upipe.exe` 绝对路径。
- `UNITY_PROJECT_PATH` 指向仓库内的 Unity 项目目录，默认为仓库根目录。

默认运行全部 EditMode 和 PlayMode 测试。提供 `affected_from` 和 `affected_to` 可按 Git 版本区间选测。启用 `require_match` 后零匹配返回 `20`。启用 `build` 后，测试通过才会构建 Windows Player，默认用项目 Build Settings 中启用的场景。

也可在 Runner 上直接调用同一脚本：

```powershell
pwsh -File ./scripts/run-unity-ci.ps1 -Upipe 'C:/Tools/upipe.exe' `
  -Unity 'C:/Unity/Editor/Unity.exe' -ProjectPath './Game' `
  -ArtifactDirectory 'C:/CI/Unity/job-123' -Build -Scene 'Assets/Main.unity' `
  -TestTimeout 15m -BuildTimeout 30m
```

每次使用新的 `ArtifactDirectory`。脚本在 `reports/` 内保留 `run.json` 阶段状态与退出码、`test.json`、可用的 `nunit.xml`、`build.json`（含 BuildReport 或失败详情）及各阶段的 Editor 和 stderr 日志。编译或启动阶段出错、超时等情况下，尚未生成的 NUnit XML 或 BuildReport 不会补造。脚本返回首个失败阶段的原退出码。模板即使在该步骤失败时也会上传已生成的报告，保留 14 天。Player 文件位于同次执行目录的 `player/`，可按需增加单独的上传步骤。

## Player 启动验收

启用 `capture_player`（脚本参数 `-CapturePlayer`）并保持 `build` 开启，可在构建通过后启动该次 Windows IL2CPP Development Player。项目的 Standalone 脚本后端需为 IL2CPP，Runner 需能用 Direct3D 11 渲染。使用 CLI v0.4.6 或更高版本，构建需包含 Pipeline 启动截图功能。填写目标场景或等待帧数时，构建需包含 Pipeline `0.6.0-2022.33` 或更高版本。

启动截图通过 `Camera.main` 渲染。目标场景在等待结束时需要有启用的相机，所在对象必须激活并设置 `MainCamera` 标签。只把对象命名为 MainCamera 不会设置标签。若测试和构建成功、Player 返回 20，先查 `reports/player-startup/player.log`。看到 `needs a camera tagged MainCamera` 时，检查目标场景的相机标签及启用时间。在 `player.json` 核对场景、就绪帧、实际帧和进程退出码。此截图用于验证启动后的相机画面。检查屏幕合成结果时，使用[工作流的屏幕采集](WORKFLOWS.md)。

```powershell
& ./scripts/run-unity-ci.ps1 -Upipe 'C:/Tools/upipe.exe' `
  -Unity 'C:/Unity/Editor/Unity.exe' -ProjectPath './Game' `
  -ArtifactDirectory 'C:/CI/Unity/job-124' -Build -CapturePlayer `
  -Scene 'Assets/Boot.unity','Assets/Main.unity' `
  -PlayerWaitForScene 'Assets/Main.unity' -PlayerSettleFrames 8 -PlayerTimeout 1m
```

模板的 `player_wait_for_scene` 和 `player_settle_frames` 对应场景与帧数。报告增加 `reports/player.json` 和 `reports/player-startup/` 中的日志、截图及帧回执。超时时保留已生成的 Player 日志并返回 `21`。测试或构建失败时该阶段保持 `not_run`，脚本返回先前阶段的失败退出码。上传步骤会一并归档这些证据。

## 变更体检

添加 `repo_base`（脚本参数 `-RepoBase`）可在启动 Editor 前运行 `repo-check` 和 `asset-impact`。Git PR 评审可在模板中选择可信的目标分支，并提供与当前 checkout 对应的基线提交。体检、影响报告和默认选测使用同一对解析后的提交。进入 Unity 测试前，脚本确认 HEAD 未变化，且没有未提交的项目文件变更。启用体检时省略 `affected_from` 和 `affected_to`，也可用脚本的 `-TestFilter` 指定测试。

两份报告分别写入 `reports/repo-check.json` 和 `reports/asset-impact.json`，并保留对应 stderr 日志。脚本默认以新增错误和新增失效引用阻断，历史问题仍可在报告中查询。`-RepoFailOn warning` 也阻断体检告警。`report_only_references`（`-ReportOnlyReferences`）只报告新增失效引用。引用扫描不完整时 `run.json` 的 `assetImpact.state` 标为 `incomplete` 并返回 `20`，原始报告列出跳过的资产。

P4 评审设置 `repo_base` 为已提交 CL，并提供 `p4_shelved`（`-P4Shelved`）。配置项目的 `UPIPE_P4_ROOT`，在 Runner 环境提供 `UPIPE_P4_OPS`、`P4PORT`、`P4USER`、`P4CLIENT` 及已有 P4 登录状态。两份报告的搁置摘要须一致。P4 模式只读取 depot，跳过 Unity 测试与构建。Git 也可用 `-ReviewOnly` 只生成评审报告。
