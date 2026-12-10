# Shared Windows PowerShell 5.1 helpers. Dot-source from install/uninstall.
function Get-MouTask([string]$Name) {
    Get-ScheduledTask -TaskPath '\' -ErrorAction Stop | Where-Object { $_.TaskName -eq $Name }
}
function Get-AccountSid([string]$Name) {
    if ($Name -match '^S-1-') { return $Name }
    return (New-Object Security.Principal.NTAccount($Name)).Translate([Security.Principal.SecurityIdentifier]).Value
}
function Assert-TaskOwner($Task, [string]$Sid) {
    if ($null -ne $Task -and (Get-AccountSid $Task.Principal.UserId) -ne $Sid) {
        throw "別ユーザーのタスク $($Task.TaskName) は変更しません。"
    }
}
function Invoke-MouElevation([string]$Script, [string]$Sid, [string[]]$Flags) {
    $arguments = '-NoProfile -ExecutionPolicy Bypass -File "' + $Script + '" -ExpectedSid "' + $Sid + '"'
    foreach ($flag in $Flags) { $arguments += ' ' + $flag }
    Write-Host 'タスクの変更に管理者権限が必要です。UACで許可してください。'
    $child = Start-Process -FilePath (Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe') -Verb RunAs -ArgumentList $arguments -WorkingDirectory (Split-Path -Parent $Script) -Wait -PassThru
    if ($child.ExitCode -ne 0) { throw "管理者インストーラーが失敗しました (終了コード: $($child.ExitCode))。" }
}
function Stop-MouTask([string]$Name) {
    $task = Get-MouTask $Name
    if ($null -eq $task) { return }
    if ($task.State -in @('Running','Queued')) { Stop-ScheduledTask -TaskName $Name -TaskPath '\' }
    $deadline = (Get-Date).AddSeconds(10)
    while ((Get-MouTask $Name).State -in @('Running','Queued')) {
        if ((Get-Date) -gt $deadline) { throw "タスク $Name を停止できませんでした。" }
        Start-Sleep -Milliseconds 200
    }
}
function Stop-InstalledMouProcess([string]$Exe) {
    # Only the installed exe in this interactive session, not other portable copies.
    $session = (Get-Process -Id $PID).SessionId
    foreach ($p in @(Get-Process -Name MouScrollRust -ErrorAction SilentlyContinue)) {
        if ($p.SessionId -eq $session -and $p.Path -and [string]::Equals($p.Path, $Exe, [StringComparison]::OrdinalIgnoreCase)) {
            if ($p.HasExited) { continue }
            Stop-Process -Id $p.Id -Force -ErrorAction Stop
            if (-not $p.WaitForExit(10000)) { throw "MouScroll (PID $($p.Id)) を停止できませんでした。" }
        }
    }
}

function Restore-GoTask($Record,[string]$Sid) {
    if ($null -eq $Record) {return}
    $t=Get-MouTask 'StartMouScrollGo'
    Assert-TaskOwner $t $Sid
    if ($null -eq $t) {return}
    if ($Record.Enabled) {
        Enable-ScheduledTask -TaskName 'StartMouScrollGo' -TaskPath '\' | Out-Null
        if ($Record.Running) {Start-ScheduledTask -TaskName 'StartMouScrollGo' -TaskPath '\'}
    } else {
        Disable-ScheduledTask -TaskName 'StartMouScrollGo' -TaskPath '\' | Out-Null
    }
}
