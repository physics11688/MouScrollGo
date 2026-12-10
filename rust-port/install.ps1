[CmdletBinding()]
param([switch]$Elevated,[switch]$Standard,[switch]$NoStart,[string]$ExpectedSid)
$ErrorActionPreference='Stop'
. (Join-Path $PSScriptRoot 'task-common.ps1')
if($Elevated -and $Standard){throw '-Elevated と -Standard は同時指定できません。'}
$id=[Security.Principal.WindowsIdentity]::GetCurrent();$sid=$id.User.Value
if($ExpectedSid -and $ExpectedSid -ne $sid){throw '別ユーザーで昇格したため中止しました。'}
$admin=(New-Object Security.Principal.WindowsPrincipal($id)).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
$task='StartMouScrollRust'
$dir=Join-Path $env:LOCALAPPDATA 'MouScrollRust';$exe=Join-Path $dir 'MouScrollRust.exe'
$source=Join-Path $PSScriptRoot 'MouScrollRust.exe';$cfg=Join-Path $dir 'config.json';$marker=Join-Path $dir 'previous-go-task.json'
$files=@('MouScrollRust.exe','MouScroll.ico','README.md','install.ps1','uninstall.ps1','uninstall.cmd','task-common.ps1')
foreach($f in ($files+@('config.json'))){if(-not(Test-Path -LiteralPath (Join-Path $PSScriptRoot $f) -PathType Leaf)){throw "配布ファイルがありません: $f"}}
$current=Get-MouTask $task;$go=Get-MouTask 'StartMouScrollGo'
Assert-TaskOwner $current $sid;Assert-TaskOwner $go $sid
$highest=($current -and $current.Principal.RunLevel -eq 'Highest') -or ($go -and $go.Principal.RunLevel -eq 'Highest')
$level=if($Elevated -or ($highest -and -not $Standard)){'Highest'}else{'Limited'}
if(($highest -or $level -eq 'Highest') -and -not $admin){
    $flags=@();if($Elevated){$flags+='-Elevated'};if($Standard){$flags+='-Standard'};if($NoStart){$flags+='-NoStart'}
    Invoke-MouElevation -Script $PSCommandPath -Sid $sid -Flags $flags;return
}
New-Item -ItemType Directory -Force -Path $dir|Out-Null
if(-not(Test-Path -LiteralPath $cfg)){
    $oldCfg=Join-Path $env:LOCALAPPDATA 'MouScroll\config.json'
    if(Test-Path -LiteralPath $oldCfg -PathType Leaf){Copy-Item -LiteralPath $oldCfg -Destination $cfg}else{Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'config.json') -Destination $cfg}
}
$p=Start-Process -FilePath $source -ArgumentList ('--validate-config "'+$cfg+'"') -Wait -PassThru
if($p.ExitCode -ne 0){throw "設定ファイルが無効です: $cfg"}
$oldXml=if($current){Export-ScheduledTask -TaskName $task -TaskPath '\'}
$oldRunning=$current -and $current.State -in @('Running','Queued')
$prior=if($go){[pscustomobject]@{Enabled=[bool]$go.Settings.Enabled;Running=($go.State -in @('Running','Queued'))}}
$markerExisted=Test-Path -LiteralPath $marker
$backupDir=Join-Path $dir ('.backup-'+[Guid]::NewGuid().ToString('N'));New-Item -ItemType Directory -Path $backupDir|Out-Null
$changed=@();$taskChanged=$false;$goChanged=$false;$markerCreated=$false;$ok=$false
try{
    Stop-MouTask $task;Stop-InstalledMouProcess $exe
    if($go){
        if(-not $markerExisted){$prior|ConvertTo-Json|Set-Content -LiteralPath $marker -Encoding UTF8;$markerCreated=$true}
        $goChanged=$true;Disable-ScheduledTask -TaskName 'StartMouScrollGo' -TaskPath '\'|Out-Null;Stop-MouTask 'StartMouScrollGo'
    }
    foreach($f in $files){
        $from=Join-Path $PSScriptRoot $f;$to=Join-Path $dir $f
        if([string]::Equals([IO.Path]::GetFullPath($from),[IO.Path]::GetFullPath($to),[StringComparison]::OrdinalIgnoreCase)){continue}
        if(Test-Path -LiteralPath $to){Copy-Item -LiteralPath $to -Destination (Join-Path $backupDir $f)}
        $changed+=$f;Copy-Item -LiteralPath $from -Destination $to -Force
    }
    $a=New-ScheduledTaskAction -Execute $exe -WorkingDirectory $dir
    $tr=New-ScheduledTaskTrigger -AtLogOn -User $id.Name
    $pr=New-ScheduledTaskPrincipal -UserId $id.Name -LogonType Interactive -RunLevel $level
    $st=New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
    $taskChanged=$true
    Register-ScheduledTask -TaskName $task -TaskPath '\' -Action $a -Trigger $tr -Principal $pr -Settings $st -Description 'MouScroll Rust' -Force|Out-Null
    if(-not $NoStart){
        Start-ScheduledTask -TaskName $task -TaskPath '\'
        $end=(Get-Date).AddSeconds(10)
        do{Start-Sleep -Milliseconds 250;$state=(Get-MouTask $task).State}until($state -eq 'Running' -or (Get-Date)-ge $end)
        Start-Sleep -Milliseconds 1000
        if((Get-MouTask $task).State -ne 'Running'){throw 'Rust版の起動確認に失敗しました。手動起動のGo版を終了してください。'}
    }
    $ok=$true
}catch{
    $failure=$_
    try{
        if($taskChanged){Stop-MouTask $task;Stop-InstalledMouProcess $exe}
        foreach($f in $changed){$to=Join-Path $dir $f;$saved=Join-Path $backupDir $f;if(Test-Path -LiteralPath $saved){Copy-Item -LiteralPath $saved -Destination $to -Force}else{Remove-Item -LiteralPath $to -Force -ErrorAction SilentlyContinue}}
        if($taskChanged){if($oldXml){Register-ScheduledTask -TaskName $task -TaskPath '\' -Xml $oldXml -Force|Out-Null}else{Unregister-ScheduledTask -TaskName $task -TaskPath '\' -Confirm:$false -ErrorAction SilentlyContinue}}
        if($goChanged){Restore-GoTask $prior $sid}
        if($markerCreated){Remove-Item -LiteralPath $marker -Force}
        if($oldRunning){Start-ScheduledTask -TaskName $task -TaskPath '\'}
        $ok=$true
    }catch{Write-Warning "自動復元に失敗しました。バックアップ: $backupDir / $_"}
    throw $failure
}finally{if($ok){Remove-Item -LiteralPath $backupDir -Recurse -Force -ErrorAction SilentlyContinue}}
Write-Host "インストール完了: $dir"
Write-Host "タスク: $task ($level)"
Write-Host 'Go版のタスクは削除せず無効化しました。Rust版のアンインストールで復元します。'
