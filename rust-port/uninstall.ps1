[CmdletBinding()]
param([switch]$Purge,[string]$ExpectedSid)
$ErrorActionPreference='Stop'
. (Join-Path $PSScriptRoot 'task-common.ps1')
$id=[Security.Principal.WindowsIdentity]::GetCurrent();$sid=$id.User.Value
if($ExpectedSid -and $ExpectedSid -ne $sid){throw '別ユーザーのため中止しました。'}
$admin=(New-Object Security.Principal.WindowsPrincipal($id)).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
$task='StartMouScrollRust';$dir=Join-Path $env:LOCALAPPDATA 'MouScrollRust';$exe=Join-Path $dir 'MouScrollRust.exe';$marker=Join-Path $dir 'previous-go-task.json'
$current=Get-MouTask $task;$go=Get-MouTask 'StartMouScrollGo'
Assert-TaskOwner $current $sid;Assert-TaskOwner $go $sid
$record=if(Test-Path -LiteralPath $marker -PathType Leaf){Get-Content -LiteralPath $marker -Raw|ConvertFrom-Json}
$highest=($current -and $current.Principal.RunLevel -eq 'Highest') -or ($record -and $go -and $go.Principal.RunLevel -eq 'Highest')
if($highest -and -not $admin){$flags=@();if($Purge){$flags+='-Purge'};Invoke-MouElevation -Script $PSCommandPath -Sid $sid -Flags $flags;return}
Stop-MouTask $task;Stop-InstalledMouProcess $exe
if($current){Unregister-ScheduledTask -TaskName $task -TaskPath '\' -Confirm:$false}
Restore-GoTask $record $sid
$files=@('MouScrollRust.exe','MouScroll.ico','README.md','install.ps1','uninstall.ps1','uninstall.cmd','task-common.ps1','previous-go-task.json')
if($Purge){$files+=@('config.json','mouscroll.log','mouscroll.log.1')}
foreach($f in $files){$p=Join-Path $dir $f;if(Test-Path -LiteralPath $p -PathType Leaf){Remove-Item -LiteralPath $p -Force}}
if((Test-Path -LiteralPath $dir) -and @(Get-ChildItem -LiteralPath $dir -Force).Count -eq 0){try{Remove-Item -LiteralPath $dir}catch{Write-Warning "空のフォルダを削除できません: $dir"}}
Write-Host 'Rust版をアンインストールしました。以前のGo版タスク設定を復元しました。'
