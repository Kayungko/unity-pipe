# Windows 安装、升级与诊断

以下命令适用于 v0.9.2 起的 Windows CLI 和 PowerShell 7。先从同一版 Release 下载 `upipe.exe`、UPM 压缩包和 `SHA256SUMS`。升级时保留旧版文件，先在独立目录试用新 CLI。全程显式选择工程，安装和诊断可以在 Editor 关闭时执行。

## 1. 核对下载

在下载目录运行。先把工程路径和 Skill 根目录改成目标位置。示例选择 Codex，`$skills` 指向 `unity-pipeline` 的上级目录。

```powershell
$project = 'D:\Unity\Example'
$skills = Join-Path $HOME '.codex/skills'
$cli = (Resolve-Path ./upipe.exe).Path
$archive = (Resolve-Path ./com.unity.pipeline-0.6.0-2022.57.tgz).Path
$manifest = Get-Content ./SHA256SUMS
foreach ($file in $cli, $archive) {
    $expected = "$((Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash)  $(Split-Path $file -Leaf)"
    if ($manifest -notcontains $expected) { throw "SHA256 mismatch $file" }
}
& $cli version --json
```

## 2. 预检和安装

```powershell
& $cli pkg-install --project-path $project --source $archive --dry-run --json
& $cli plugin install --bundled --skill unity-pipeline --target-dir $skills --dry-run --json
```

核对项目、目标目录和改动。受版本管理的只读目录应先按项目流程处理。确认后执行下列命令。

```powershell
& $cli pkg-install --project-path $project --source $archive --json
if ($LASTEXITCODE) { throw 'UPM install failed' }
& $cli plugin install --bundled --skill unity-pipeline --target-dir $skills --json
if ($LASTEXITCODE) { throw 'Skill install failed' }
```

升级使用相同步骤。UPM 默认保留旧版多余文件，先检查 `removed`。Skill 更新前会将有差异的目录备份到同级 `skills-backup`，核对个人修改后再决定如何保留。内容一致时复装 UPM 的 `written` 和 Skill 的 `installs[].files` 均为 0，Skill 不产生新备份。

## 3. 离线核对

```powershell
& $cli doctor --project-path $project --target-dir $skills --source $archive --json
```

该命令只读，不启动 Unity。退出 0 查看 `data.checks`，退出 20 查看 `error.data.checks`，退出 2 检查参数。按 `component` 识别检查项，按 `status` 和 `hint` 处理异常。

| 检查项 | 检查内容 |
| --- | --- |
| cli | 当前执行文件的 SHA256，版本及提交。切换终端后核对实际使用的路径。 |
| project | 从 ProjectVersion.txt 提取编辑器版本。该结果不证明本机已安装或授权相应 Unity。 |
| upm | 内嵌包名、版本和 package.json 的 SHA256。提供压缩包时还按安装器规则核对文件差异。 |
| archive | 可选。压缩包 SHA256、包名和版本，需另与下载清单核对。 |
| skill | SKILL.md 的 SHA256，并比较随包参考文件和目录结构。 |

缺失时先确认路径。版本不符时重新选择同版 CLI 和 UPM。内容不符时先查看本地改动，避免覆盖个人文件。安装完成后重新开启 AI 会话，启动目标 Editor，通过 `wait ready` 和 `catalog --inputs` 核对在线能力。
