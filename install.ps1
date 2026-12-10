[CmdletBinding()]
param([switch]$Elevated,[switch]$Standard,[switch]$NoStart,[string]$ExpectedSid)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'task-common.ps1')
$task = 'StartMouScrollGo'
$legacyTask = 'StartMouScroll'
if (-not $env:LOCALAPPDATA) { throw 'LOCALAPPDATA が見つかりません。' }
$dir = Join-Path $env:LOCALAPPDATA 'MouScroll'
$oldExe = Join-Path $HOME 'local\bin\MouScroll.exe'
$exe = Join-Path $dir 'MouScroll.exe'
$source = Join-Path $PSScriptRoot 'MouScroll.exe'
if (-not (Test-Path -LiteralPath $source -PathType Leaf)) { throw 'MouScroll.exe が見つかりません。ZIPをすべて展開してください。' }
if ($Elevated -and $Standard) { throw '-Elevated と -Standard は同時に指定できません。' }
$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
$sid = $identity.User.Value
if ($ExpectedSid -and $ExpectedSid -ne $sid) { throw '別ユーザーとして昇格しました。元のユーザーの設定を守るため処理を中止しました。' }
$principal = New-Object Security.Principal.WindowsPrincipal($identity)
$isAdmin = $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
$new = Get-MouTask $task
$old = Get-MouTask $legacyTask
Assert-TaskOwner $new $sid
Assert-TaskOwner $old $sid
$existing = if ($null -ne $new) { $new } else { $old }
$highest = ($null -ne $existing -and $existing.Principal.RunLevel -eq 'Highest')
$level = if ($Elevated -or ($highest -and -not $Standard)) { 'Highest' } else { 'Limited' }
$requiresAdmin = ($level -eq 'Highest' -or ($null -ne $new -and $new.Principal.RunLevel -eq 'Highest') -or ($null -ne $old -and $old.Principal.RunLevel -eq 'Highest'))
if ($requiresAdmin -and -not $isAdmin) {
    $flags = @()
    if ($Elevated) { $flags += '-Elevated' }
    if ($Standard) { $flags += '-Standard' }
    if ($NoStart) { $flags += '-NoStart' }
    Invoke-MouElevation -Script $PSCommandPath -Sid $sid -Flags $flags
    Write-Host '更新が完了しました。'
    return
}
$cfgDir = Join-Path $env:LOCALAPPDATA 'MouScroll'
$cfg = Join-Path $cfgDir 'config.json'
$legacy = Join-Path $HOME 'local\bin\config.json'
New-Item -ItemType Directory -Force -Path $dir | Out-Null
function Test-MouConfig([string]$Path) {
    $p = Start-Process -FilePath $source -ArgumentList ('--validate-config "'+$Path+'"') -Wait -PassThru
    return $p.ExitCode -eq 0
}
if (-not (Test-Path -LiteralPath $cfg)) {
    $migrated = $false
    if (Test-Path -LiteralPath $legacy -PathType Leaf) {
        try {
            $oldJson = Get-Content -LiteralPath $legacy -Raw | ConvertFrom-Json
            if ($null -ne $oldJson.PSObject.Properties['flick_min_speed'] -and (Test-MouConfig $legacy)) {
                Copy-Item -LiteralPath $legacy -Destination $cfg
                $migrated = $true
            }
        } catch { Write-Warning '旧設定ファイルは移行できませんでした。' }
    }
    if (-not $migrated) { Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'config.json') -Destination $cfg }
} elseif (Test-Path -LiteralPath $legacy -PathType Leaf) {
    Write-Warning "旧設定も存在します: $legacy。現在の設定 $cfg を維持します。"
}
if (-not (Test-MouConfig $cfg)) { throw "設定ファイルが無効です。更新前に修正してください: $cfg" }

# Save task definitions and the previous exe for rollback. No Python files are deleted.
$newXml = if ($null -ne $new) { Export-ScheduledTask -TaskName $task -TaskPath '\' }
$oldXml = if ($null -ne $old) { Export-ScheduledTask -TaskName $legacyTask -TaskPath '\' }
$newRunning = ($null -ne $new -and $new.State -in @('Running','Queued'))
$oldRunning = ($null -ne $old -and $old.State -in @('Running','Queued'))
$backup = $null
$assets = @('uninstall.ps1','task-common.ps1','uninstall.cmd','install.ps1','MouScroll.ico','README.md')
$assetBackups = @{}
$assetChanges = @()
foreach ($name in $assets) {
    if (-not (Test-Path -LiteralPath (Join-Path $PSScriptRoot $name) -PathType Leaf)) { throw "配布ファイルがありません: $name" }
}
$oldExeWasRegistered = (($null -ne $new -and $new.Actions.Execute -contains $oldExe) -or ($null -ne $old -and $old.Actions.Execute -contains $oldExe))
$hadExe = Test-Path -LiteralPath $exe -PathType Leaf
$replaceExe = -not [string]::Equals([IO.Path]::GetFullPath($source), [IO.Path]::GetFullPath($exe), [StringComparison]::OrdinalIgnoreCase)
$exeChanged = $false
$taskChanged = $false
$oldRemovalAttempted = $false
try {
    Write-Host '旧バージョンを停止しています。'
    Stop-MouTask $task
    Stop-MouTask $legacyTask
    Stop-InstalledMouProcess $exe
    Stop-InstalledMouProcess $oldExe
    if ($replaceExe) {
        if ($hadExe) {
            $backup = Join-Path $dir ('MouScroll.exe.backup.' + [Guid]::NewGuid().ToString('N'))
            Copy-Item -LiteralPath $exe -Destination $backup
        }
        $exeChanged = $true
        Copy-Item -LiteralPath $source -Destination $exe -Force
    }
    foreach ($name in $assets) {
        $from = Join-Path $PSScriptRoot $name
        $to = Join-Path $dir $name
        if ([string]::Equals([IO.Path]::GetFullPath($from), [IO.Path]::GetFullPath($to), [StringComparison]::OrdinalIgnoreCase)) { continue }
        if (Test-Path -LiteralPath $to -PathType Leaf) {
            $saved = $to + '.backup.' + [Guid]::NewGuid().ToString('N')
            Copy-Item -LiteralPath $to -Destination $saved
            $assetBackups[$name] = $saved
        }
        $assetChanges += $name
        Copy-Item -LiteralPath $from -Destination $to -Force
    }
    $action = New-ScheduledTaskAction -Execute $exe -WorkingDirectory $dir
    $trigger = New-ScheduledTaskTrigger -AtLogOn -User $identity.Name
    $principalTask = New-ScheduledTaskPrincipal -UserId $identity.Name -LogonType Interactive -RunLevel $level
    $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
    $taskChanged = $true
    Register-ScheduledTask -TaskName $task -TaskPath '\' -Action $action -Trigger $trigger -Principal $principalTask -Settings $settings -Description 'MouScroll (Go) - interactive mouse gestures' -Force | Out-Null
    $registered = Get-MouTask $task
    if ($null -eq $registered -or $registered.Actions.Execute -ne $exe -or $registered.Principal.RunLevel.ToString() -ne $level -or (Get-AccountSid $registered.Principal.UserId) -ne $sid) { throw '新タスクの登録確認に失敗しました。' }
    if (-not $NoStart) {
        Start-ScheduledTask -TaskName $task -TaskPath '\'
        $deadline = (Get-Date).AddSeconds(10)
        do {
            Start-Sleep -Milliseconds 250
            $state = (Get-MouTask $task).State
        } until ($state -eq 'Running' -or (Get-Date) -ge $deadline)
        if ($state -ne 'Running') { throw '新しいMouScrollが起動しませんでした。' }
        Start-Sleep -Milliseconds 1000
        if ((Get-MouTask $task).State -ne 'Running') { throw '新しいMouScrollが起動直後に終了しました。' }
    }
    # Remove the obsolete task only after the replacement is registered and started.
    if ($null -ne $old) {
        $oldRemovalAttempted = $true
        Unregister-ScheduledTask -TaskName $legacyTask -TaskPath '\' -Confirm:$false
        if ($null -ne (Get-MouTask $legacyTask)) { throw '旧タスクの削除を確認できませんでした。' }
    }
} catch {
    $failure = $_
    Write-Warning '更新に失敗しました。旧状態への復元を試みます。'
    $rollbackFailed = $false
    try {
        if ($taskChanged) { Stop-MouTask $task; Stop-InstalledMouProcess $exe }
        if ($exeChanged) {
            if ($hadExe) { Copy-Item -LiteralPath $backup -Destination $exe -Force }
            elseif (Test-Path -LiteralPath $exe) { Remove-Item -LiteralPath $exe -Force }
        }
        foreach ($name in $assetChanges) {
            $to = Join-Path $dir $name
            if ($assetBackups.ContainsKey($name)) { Copy-Item -LiteralPath $assetBackups[$name] -Destination $to -Force }
            elseif (Test-Path -LiteralPath $to) { Remove-Item -LiteralPath $to -Force }
        }
        if ($taskChanged) {
            if ($newXml) { Register-ScheduledTask -TaskName $task -TaskPath '\' -Xml $newXml -Force | Out-Null }
            elseif ($null -ne (Get-MouTask $task)) { Unregister-ScheduledTask -TaskName $task -TaskPath '\' -Confirm:$false }
        }
        if ($oldRemovalAttempted -and $oldXml -and $null -eq (Get-MouTask $legacyTask)) {
            Register-ScheduledTask -TaskName $legacyTask -TaskPath '\' -Xml $oldXml -Force | Out-Null
        }
        if ($newRunning) { Start-ScheduledTask -TaskName $task -TaskPath '\' }
        if ($oldRunning) { Start-ScheduledTask -TaskName $legacyTask -TaskPath '\' }
    } catch {
        $rollbackFailed = $true
        Write-Warning "自動復元にも失敗しました: $_"
        if ($backup) { Write-Warning "旧exeのバックアップ: $backup" }
    }
    if (-not $rollbackFailed -and $backup -and (Test-Path -LiteralPath $backup)) { Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue }
    if (-not $rollbackFailed) { foreach ($saved in $assetBackups.Values) { Remove-Item -LiteralPath $saved -Force -ErrorAction SilentlyContinue } }
    throw $failure
}
if ($backup -and (Test-Path -LiteralPath $backup)) { Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue }
foreach ($saved in $assetBackups.Values) { Remove-Item -LiteralPath $saved -Force -ErrorAction SilentlyContinue }
# Retire the previous Go executable only after the new scheduled task succeeds.
if ($oldExeWasRegistered -and (Test-Path -LiteralPath $oldExe -PathType Leaf)) {
    try { Remove-Item -LiteralPath $oldExe -Force } catch { Write-Warning "旧exeを削除できませんでした: $oldExe" }
}
Write-Host "インストールフォルダ: $dir"
Write-Host "インストール完了: $exe"
Write-Host "設定ファイル: $cfg"
Write-Host "自動起動タスク: $task ($level)"
Get-MouTask $task | Select-Object TaskName,State
