[CmdletBinding()]
param([switch]$Purge,[string]$ExpectedSid)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'task-common.ps1')
$task = 'StartMouScrollGo'
if (-not $env:LOCALAPPDATA) { throw 'LOCALAPPDATA が見つかりません。' }
$dir = Join-Path $env:LOCALAPPDATA 'MouScroll'
$exe = Join-Path $dir 'MouScroll.exe'
$oldExe = Join-Path $HOME 'local\bin\MouScroll.exe'
$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
$sid = $identity.User.Value
if ($ExpectedSid -and $ExpectedSid -ne $sid) { throw '別ユーザーとして昇格したため中止しました。' }
$principal = New-Object Security.Principal.WindowsPrincipal($identity)
$isAdmin = $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
$current = Get-MouTask $task
Assert-TaskOwner $current $sid
if ($null -ne $current -and $current.Principal.RunLevel -eq 'Highest' -and -not $isAdmin) {
    $flags = @()
    if ($Purge) { $flags += '-Purge' }
    Invoke-MouElevation -Script $PSCommandPath -Sid $sid -Flags $flags
    Write-Host 'アンインストールが完了しました。'
    return
}
$legacy = Get-MouTask 'StartMouScroll'
if ($null -ne $legacy -and ($legacy.Actions.Execute -contains $exe -or $legacy.Actions.Execute -contains $oldExe)) { throw '旧タスクもこのexeを使用しています。先に新インストーラーで移行してください。' }
Stop-MouTask $task
Stop-InstalledMouProcess $exe
# Support an older Go installation if this script is run from the downloaded ZIP.
$wasOld = $null -ne $current -and $current.Actions.Execute -contains $oldExe
if ($wasOld) { Stop-InstalledMouProcess $oldExe }
if ($null -ne $current) { Unregister-ScheduledTask -TaskName $task -TaskPath '\' -Confirm:$false }
if ($wasOld -and (Test-Path -LiteralPath $oldExe -PathType Leaf)) { Remove-Item -LiteralPath $oldExe -Force }
$files = @('MouScroll.exe','MouScroll.ico','README.md','install.ps1','uninstall.cmd','task-common.ps1','uninstall.ps1')
if ($Purge) { $files += @('config.json','mouscroll.log') }
foreach ($name in $files) {
    $file = Join-Path $dir $name
    if (Test-Path -LiteralPath $file -PathType Leaf) { Remove-Item -LiteralPath $file -Force }
}
# Never recursively delete: unrelated files and backups must be preserved.
if ((Test-Path -LiteralPath $dir -PathType Container) -and @(Get-ChildItem -LiteralPath $dir -Force).Count -eq 0) {
    try { Remove-Item -LiteralPath $dir } catch { Write-Warning "空のフォルダを削除できませんでした: $dir" }
}
if ($Purge) { Write-Host 'アンインストール完了。設定とログも削除しました。' }
else { Write-Host "アンインストール完了。設定ファイルとログは保持しました: $dir" }
