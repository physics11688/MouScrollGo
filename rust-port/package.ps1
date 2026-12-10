param([switch]$SkipBuild)
$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
if(-not $SkipBuild){cargo build --release --manifest-path (Join-Path $PSScriptRoot 'Cargo.toml');if($LASTEXITCODE -ne 0){throw 'ビルド失敗'}}
$dist=Join-Path $PSScriptRoot 'dist';New-Item -ItemType Directory -Force -Path $dist|Out-Null
Copy-Item (Join-Path $PSScriptRoot 'target\release\mouscroll-core.exe') (Join-Path $dist 'MouScrollRust.exe') -Force
Copy-Item (Join-Path $root 'MouScroll.ico') $dist -Force
$cfg=Join-Path $dist 'config.json'
if(-not(Test-Path -LiteralPath $cfg)){Copy-Item (Join-Path $root 'config.json') $cfg}
foreach($f in @('README.md','install.ps1','uninstall.ps1','uninstall.cmd','task-common.ps1')){Copy-Item (Join-Path $PSScriptRoot $f) $dist -Force}
Get-Item (Join-Path $dist 'MouScrollRust.exe')|Select-Object Name,Length
Get-FileHash (Join-Path $dist 'MouScrollRust.exe') -Algorithm SHA256
