# MouScroll Rust 0.2.1（試験版）

Go版の操作感とJSON互換性を維持しながら、軽量なWindows x64ネイティブアプリへ移植しています。このブランチはRust専用です。Go版はmainブランチにあります。

## 操作デモ

以下の2つのGIFは [Python版 MouScroll](https://github.com/physics11688/MouScroll) の操作デモです。Rust版でも基本操作は共通です。

### 画面の端でホイールを回す

![画面端のホイール操作のデモ（Python版）](https://raw.githubusercontent.com/physics11688/MouScroll/main/pic/demo.gif)

### マウスを左右に勢いよく動かす

![高速移動による仮想デスクトップ切り替え（Python版）](https://raw.githubusercontent.com/physics11688/MouScroll/main/pic/pic3.gif)

### タスクトレイから設定を開く

![タスクトレイで右クリック（Go版の参考デモ）](https://raw.githubusercontent.com/physics11688/MouScrollGo/rust-port/pic/task.gif)

※ 設定画面の外観はRust版と異なります。

## ダウンロードと起動
**[MouScroll Rust v0.2.1 をダウンロード（Windows 64bit・ZIP）](https://github.com/physics11688/MouScrollGo/releases/download/rust-v0.2.1/MouScrollRust-v0.2.1-windows-x64.zip)**

1. ZIPをダウンロードして、すべて展開します。
2. `MouScrollRust.exe` をダブルクリックして起動します。

GitHubへのログインは不要です。今回は試験版（プレリリース）です。[リリース詳細](https://github.com/physics11688/MouScrollGo/releases/tag/rust-v0.2.1)も参照してください。
Go版と同時に動かさないでください（共通Mutex）。単発試用はGo版を終了して MouScrollRust.exe を起動します。Python版も停止してください。

## 自動起動インストール
```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\install.ps1
```
インストール先は `%LOCALAPPDATA%\MouScrollRust`、タスクは `StartMouScrollRust`。Go版の設定があれば初回だけコピーします。既存のGoタスクは削除せず無効化し、Rust版のアンインストール時に以前の状態へ復元します。必要な場合のみUACを表示します。Rust版の更新時は設定を保持します。手動起動のGo版は先に終了してください。
同じフォルダの uninstall.cmd でアンインストールできます。-Purge で設定とログも削除します。

## 操作
| 左 | 中央 | 右 |
|---|---|---|
| タスク切替 | スクリーンショット | 仮想デスクトップ切替 |
| Alt+Tab | 通常操作 | 上: Terminal / 下: VS Code |
| 上下とも表示・復元切替 (Win+D) | 下: ミュート | 上: InPrivate / 下: Google検索 |

左右への高速移動で仮想デスクトップを切り替えます。既定の速度は9500px/s、距離180px、左右の範囲5%。速度・距離方式およびPython互換方式を維持しています。

トレイから「設定...」を開くと、基本設定・高速移動の感度・アプリ別操作・詳細の4ページで設定できます。保存後に自動反映されます。トレイから一時停止・マウスフックの再登録・ログ/インストールフォルダ・終了も操作できます。

## ソースからビルド
```powershell
git clone -b rust-port https://github.com/physics11688/MouScrollGo.git MouScrollRust
cd MouScrollRust
cargo test --manifest-path .\rust-port\Cargo.toml
cargo build --release --manifest-path .\rust-port\Cargo.toml
```
GNU.LLVM版のRust (x86_64-pc-windows-gnullvm) では内蔵rust-lldと自己完結型ランタイムを利用します。
```powershell
$env:CARGO_TARGET_X86_64_PC_WINDOWS_GNULLVM_LINKER = "rust-lld"
Remove-Item Env:CARGO_ENCODED_RUSTFLAGS -ErrorAction SilentlyContinue
cargo build --release --manifest-path .\rust-port\Cargo.toml
```
Windows APIのインポートはraw-dylibに変更しました。WinLibsのライブラリパスの指定を不要にする狙いです。ビルド結果は rust-port/target/release/mouscroll-core.exe。配布はActionsのZIPを利用するか、下記のスクリプトでまとめます。
```powershell
.\rust-port\package.ps1
```

## 制約
設定GUIはWin32ネイティブ、アイコンとバージョンリソースはビルド時に埋め込みます。ExplorerのCOMフォールバックのみWindows標準PowerShellを使い、通常のマウス処理・GUIには不要です。全画面判定やタブ、UAC・タスク移行、GUI表示はWindows実機で確認してください。未署名の試験版です。

## 0.2.1 修正
- Explorer再起動時のトレイアイコン復元、失敗時の再試行。
- スリープ・セッションロックの解除時にフックを再登録。トレイの再起動も実際に再登録します。
- アプリ切替直後の誤ったカスタム操作、停止・設定変更後の古いキュー、部分的なSendInputのキー解放を修正。
- 設定画面の重複起動、Enter/Escと混在DPI表示の扱いを修正。
- 操作感の設定値・高速移動判定は変更していません。

- 配布用スクリプトで既存の dist/config.json を保持し、二重起動はダイアログを出さず終了コード2で終了します。
- ログは約512KiBで1世代ローテーションします。

左下は上下どちらのホイール操作でも Win+D を一度送信します。最後の左下スクロールから350ms空くまで方向にかかわらず連続発動を抑えます。
