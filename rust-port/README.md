# MouScroll Rust — Windows x64 試験版

Go版と並行して開発する比較用実装です。mainブランチは変更しません。
既定の高速移動速度9500px/s、距離180px、既存のJSON形式を維持します。

## ビルド・試用
Windows上でRust stable/MSVCをセットアップし、リポジトリのルートから実行:
```powershell
cargo test --manifest-path rust-port/Cargo.toml
cargo build --release --manifest-path rust-port/Cargo.toml
New-Item -ItemType Directory -Force .\rust-preview | Out-Null
Copy-Item .\rust-port\target\release\mouscroll-core.exe .\rust-preview\MouScrollRust.exe
Copy-Item .\config.json,.\MouScroll.ico .\rust-preview
```
タスクトレイからGo版を終了してからRust版を起動してください。同じMutexを使い同時起動を防ぎます。別フォルダで試すためGo版の設定や登録済みタスクを変更しません。既存タスクが再起動すると競合する場合があるので注意してください。
Rust版はトレイから終了できます。設定ファイルはexeと同じディレクトリにあり、500ms間隔で再読込します。ログも同じ場所です。
GitHub ActionsのWindowsビルドが成功すればArtifactsから試験版を取得できます。

## 実装範囲と制約
ホイール・高速移動・検索・デスクトップ表示・タスク切り替え・スクリーンショット・ミュート・VSCode/Terminal起動をWin32 APIにつなぎました。モニター境界、全画面停止、アプリ別操作、除外アプリ、設定の自動読み込み、トレイも試験実装です。
Go版のネイティブ設定GUI、インストーラー、タスクスケジューラ登録、Explorer COM fallback、VSCodeのレジストリ探索、トレイ再起動、exe埋め込みアイコンは未移植です。アプリ別操作のうち標準動作が未割当の方向は未対応です。既存のMouScroll.icoを読み込んでトレイに使います。
この試験版はWindowsでのコンパイル・実機の動作確認が必要です。Go版と完全互換ではありません。検索やExplorerアドレス取得でクリップボードを更新します。
