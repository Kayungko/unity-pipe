#requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [string] $Upipe,
    [string] $Unity,
    [Parameter(Mandatory)] [string] $ProjectPath,
    [Parameter(Mandatory)] [string] $ArtifactDirectory,
    [ValidateSet('all', 'editor', 'playmode')] [string] $Mode = 'all',
    [string] $TestFilter,
    [string] $AffectedFrom,
    [string] $AffectedTo,
    [switch] $RequireMatch,
    [switch] $Build,
    [switch] $CapturePlayer,
    [string] $PlayerWaitForScene,
    [ValidateRange(0, 2147483647)] [int] $PlayerSettleFrames = 0,
    [string] $PlayerTimeout = '1m',
    [string[]] $Scene = @(),
    [string] $TestTimeout = '15m',
    [string] $BuildTimeout = '30m',
    [string] $RepoBase,
    [ValidateSet('none', 'error', 'warning')] [string] $RepoFailOn = 'error',
    [string] $ReviewTimeout = '5m',
    [switch] $ReportOnlyReferences,
    [switch] $ReviewOnly,
    [string] $P4Shelved,
    [string] $P4Root = $env:UPIPE_P4_ROOT,
    [string] $P4Ops = $env:UPIPE_P4_OPS,
    [string] $P4Port = $env:P4PORT,
    [string] $P4User = $env:P4USER,
    [string] $P4Client = $env:P4CLIENT
)

$ErrorActionPreference = 'Stop'
# The CLI's exact exit code is recorded and returned below, including failures.
$PSNativeCommandUseErrorActionPreference = $false

$inspect = ![string]::IsNullOrWhiteSpace($RepoBase)
$shelf = ![string]::IsNullOrWhiteSpace($P4Shelved)
$offline = $ReviewOnly -or $shelf
if (!$IsWindows -or !$Upipe -or (!$Unity -and !$offline) -or !$ProjectPath -or !$ArtifactDirectory -or
    ([bool]$AffectedFrom -ne [bool]$AffectedTo) -or ($TestFilter -and $AffectedFrom)) {
    Write-Error -ErrorAction Continue 'Use Windows, supply the tool and project paths, and choose either a filter or both Git revisions.'
    exit 2
}
if ($CapturePlayer -and (!$Build -or $offline)) {
    Write-Error -ErrorAction Continue 'CapturePlayer requires Build and a Unity test run.'
    exit 2
}
if (($offline -and (!$inspect -or $Build -or $TestFilter -or $AffectedFrom -or $RequireMatch)) -or
    ($inspect -and $AffectedFrom) -or
    ($shelf -and (!$P4Root -or !$P4Ops -or !$P4Port -or !$P4User -or !$P4Client))) {
    Write-Error -ErrorAction Continue 'Use RepoBase for review. Review-only runs take no Unity test or build options. P4 shelf review requires P4 connection and bridge settings.'
    exit 2
}

$Upipe = [IO.Path]::GetFullPath($Upipe)
if (!$offline) { $Unity = [IO.Path]::GetFullPath($Unity) }
$ProjectPath = [IO.Path]::GetFullPath($ProjectPath)
$ArtifactDirectory = [IO.Path]::GetFullPath($ArtifactDirectory)
if (Test-Path -LiteralPath $ArtifactDirectory) {
    Write-Error -ErrorAction Continue 'ArtifactDirectory must be a new directory for this run.'
    exit 2
}
$reports = Join-Path $ArtifactDirectory 'reports'
New-Item -ItemType Directory -Path $reports | Out-Null

$summary = [ordered]@{
    schema = 1
    startedAt = [DateTimeOffset]::UtcNow.ToString('o')
    completedAt = $null
    exitCode = $null
    stages = [ordered]@{
        test = [ordered]@{ state = 'not_run'; exitCode = $null }
        build = [ordered]@{ state = 'not_requested'; exitCode = $null }
    }
}
if ($Build) { $summary.stages.build.state = 'not_run' }
if ($CapturePlayer) { $summary.stages.player = [ordered]@{ state = 'not_run'; exitCode = $null } }
if ($offline) { $summary.stages.test.state = 'not_requested' }
if ($inspect) {
    $summary.stages.repoCheck = [ordered]@{ state = 'not_run'; exitCode = $null; newFindings = $null }
    $summary.stages.assetImpact = [ordered]@{ state = 'not_run'; exitCode = $null; complete = $null; newlyInvalid = $null }
}

function Invoke-UpipeStage {
    param([string] $Name, [string[]] $Invocation, [string] $OutputName = $Name)

    $stage = $summary.stages[$Name]
    $stage.state = 'running'
    $result = Join-Path $reports "$OutputName.json"
    $diagnostics = Join-Path $reports "$OutputName.stderr.log"
    & $Upipe @Invocation 1> $result 2> $diagnostics
    $stage.exitCode = $LASTEXITCODE
    $stage.state = if ($stage.exitCode -eq 0) { 'succeeded' } else { 'failed' }
    Write-Host "$Name finished with exit $($stage.exitCode)"
    return $stage.exitCode
}

function Invoke-UnityStage {
    param([string] $Name, [string] $Budget, [string[]] $Arguments)

    $log = Join-Path $reports "$Name.editor.log"
    $invocation = @('run', '--json', '--unity', $Unity, '--project-path', $ProjectPath,
        '--timeout', $Budget, '--log-file', $log, '--') + $Arguments
    Invoke-UpipeStage -Name $Name -Invocation $invocation
}

function Invoke-RepositoryReview {
    $shared = @('--json', '--project-path', $ProjectPath, '--timeout', $ReviewTimeout)
    $target = @('--at', 'HEAD')
    if ($shelf) {
        $target = @('--shelved', $P4Shelved)
        $shared += @('--p4-root', $P4Root, '--p4-ops', $P4Ops, '--p4-port', $P4Port, '--p4-user', $P4User, '--p4-client', $P4Client)
    }
    $repo = Invoke-UpipeStage -Name repoCheck -OutputName repo-check -Invocation (
        @('repo-check') + $shared + $target + @('--base', $RepoBase, '--fail-on', $RepoFailOn))
    $repoEnvelope = Get-Content -Raw -LiteralPath (Join-Path $reports 'repo-check.json') | ConvertFrom-Json -AsHashtable
    $repoData = if ($repoEnvelope.ok) { $repoEnvelope.data } else { $repoEnvelope.error.data }
    $from = $RepoBase
    $to = 'HEAD'
    $hasComparison = $repoData.comparison.base.revision -and $repoData.version.revision
    if ($hasComparison) {
        $from = $repoData.comparison.base.revision
        $to = $repoData.version.revision
        $summary.stages.repoCheck.newFindings = $repoData.comparison.new.Count
    }
    $impactTarget = if ($shelf) { @('--shelved', $P4Shelved) } else { @('--to', $to) }
    $impact = Invoke-UpipeStage -Name assetImpact -OutputName asset-impact -Invocation (
        @('asset-impact') + $shared + $impactTarget + @('--from', $from))

    $policy = 0
    if ($impact -eq 0) {
        $result = (Get-Content -Raw -LiteralPath (Join-Path $reports 'asset-impact.json') | ConvertFrom-Json -AsHashtable).data
        $stage = $summary.stages.assetImpact
        $stage.complete = $result.complete
        $stage.newlyInvalid = $result.newlyInvalidReferences.Count
        $wrongRevisions = $hasComparison -and ($result.from.revision -cne $from -or $result.to.revision -cne $to)
        $wrongShelf = $shelf -and $hasComparison -and (!$repoData.shelf.digest -or $repoData.shelf.digest -cne $result.shelf.digest)
        if ($wrongRevisions -or $wrongShelf) {
            $stage.state = 'snapshot_mismatch'
            $policy = 20
        } elseif ($result.complete -ne $true) {
            $stage.state = 'incomplete'
            $policy = 20
        } elseif (!$ReportOnlyReferences -and $stage.newlyInvalid -gt 0) {
            $stage.state = 'blocked'
            $policy = 20
        }
    }
    if ($repo -ne 0) { $policy = $repo }
    elseif ($impact -ne 0) { $policy = $impact }
    elseif (!$hasComparison) {
        $summary.stages.repoCheck.state = 'invalid_report'
        $policy = 50
    }
    return @{ exitCode = $policy; from = $from; to = $to }
}

$exitCode = 50
try {
    if ($inspect) {
        $review = Invoke-RepositoryReview
        $exitCode = $review.exitCode
        if ($exitCode -ne 0 -or $offline) { exit $exitCode }
        $exitCode = 50
        $head = & git -C $ProjectPath rev-parse --verify HEAD
        if ($LASTEXITCODE -ne 0 -or $head -cne $review.to) {
            $exitCode = 20
            throw 'Git HEAD changed during the repository review.'
        }
        $changed = & git -C $ProjectPath --no-optional-locks status --porcelain=v1 -- Assets Packages ProjectSettings
        if ($LASTEXITCODE -ne 0 -or $changed) {
            $exitCode = 20
            throw 'Unity tests require the reviewed checkout to have no local project changes.'
        }
        if (!$TestFilter) {
            $AffectedFrom = $review.from
            $AffectedTo = $review.to
        }
    }
    $tests = @('test', '--mode', $Mode, '--nunit', (Join-Path $reports 'nunit.xml'))
    if ($TestFilter) { $tests += "--filter=$TestFilter" }
    if ($AffectedFrom) { $tests += @('--affected', "--from=$AffectedFrom", "--to=$AffectedTo") }
    if ($RequireMatch) { $tests += '--require-match' }
    $exitCode = Invoke-UnityStage -Name test -Budget $TestTimeout -Arguments $tests
    if ($exitCode -eq 0 -and $Build) {
        $player = Join-Path $ArtifactDirectory 'player/Player.exe'
        $buildArgs = @('build', '--confirm', '--target', 'StandaloneWindows64', '--output-path', $player)
        if ($CapturePlayer) { $buildArgs += '--option=Development' }
        foreach ($scenePath in $Scene) { $buildArgs += "--scene=$scenePath" }
        # A script/runtime failure during this stage must not inherit the successful test exit.
        $exitCode = 50
        $exitCode = Invoke-UnityStage -Name build -Budget $BuildTimeout -Arguments $buildArgs
        if ($exitCode -eq 0 -and $CapturePlayer) {
            $capture = Join-Path $reports 'player-startup'
            $playerArgs = @('player-run', '--json', '--player-exe', $player, '--output-dir', $capture,
                '--timeout', $PlayerTimeout, "--settle-frames=$PlayerSettleFrames")
            if ($PlayerWaitForScene) { $playerArgs += "--wait-for-scene=$PlayerWaitForScene" }
            $exitCode = 50
            $exitCode = Invoke-UpipeStage -Name player -Invocation $playerArgs
        }
    }
} catch {
    Write-Error -ErrorAction Continue $_
    $_.ToString() | Set-Content -LiteralPath (Join-Path $reports 'runner-error.log') -Encoding utf8NoBOM
    foreach ($stage in $summary.stages.Values) {
        if ($stage.state -eq 'running') { $stage.state = 'runner_error' }
    }
} finally {
    $summary.exitCode = $exitCode
    $summary.completedAt = [DateTimeOffset]::UtcNow.ToString('o')
    $summary | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $reports 'run.json') -Encoding utf8NoBOM
}
exit $exitCode
