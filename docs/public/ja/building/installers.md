---
title: インストーラ
description: ディスクイメージ、Windows のセットアップ、Linux のパッケージと、アプリと一緒に出すコマンドラインプログラム。
group: ビルドとリリース
order: 83
---

## build が書くもの

デスクトップのターゲットでは、`build` がインストーラを `dist/releases` に書きます。

| システム | インストーラ |
| --- | --- |
| macOS | アプリを「アプリケーション」にドラッグする `.dmg`。署名と[公証](signing.md#公証notarize)済み |
| Windows | ユーザー単位でインストールし、スタートメニューのショートカットとアンインストーラを持つ `-setup.exe`。設定すれば[署名](signing.md#windows-パッケージの署名)されます |
| Linux | `/opt/<slug>` にインストールする `.deb` と Arch の `.pkg.tar.gz`、どのディストリビューションでも動く `.AppImage` |

- `build.installers: false`（または `-installers=false`）でインストーラを省き、`build.skip_installers: [macos]` で、ディスクイメージのマウントに失敗するヘッドレスの Mac などで 1 つのシステムを省きます。
- Windows のセットアップは Go だけでビルドでき、アプリの言語を話し、`/S` でサイレントインストール、`/D=<folder>` でフォルダを指定します。
- AppImage には FUSE が必要で、AppImageUpdate 用の更新情報を埋め込みます。`.zsync` も一緒にアップロードしてください。`linux.appimage_update` で別の場所を指せます。

## 画像とメタデータ

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- 背景画像に `@2x` 版を付けると Retina で鮮明です。左から 4 分の 1 にアプリのアイコン、右から 4 分の 1 に「アプリケーション」が来るので空けておいてください。
- Linux のパッケージは `linux.summary` と `linux.license` から AppStream のメタデータを書き、ソフトウェアセンターに載ります。`linux.share` のファイルはシェル補完などとして `/usr/share` の下にインストールされます。

## Windows での終了とアンインストール

セットアップとアンインストーラは、ログアウト時と同じように実行中のアプリへ終了を求めるので、アプリの `OnQuit` と `Cleanup` の関数が走ります。数秒たっても動いているアプリは強制終了します。タスクバーを隠すなどシステムを変えるアプリは、元に戻すためにアンインストーラがアプリへ渡す引数も指定できます。

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- コマンドはアプリの終了後に走り、アプリが動いていないときや `/S` のときも走ります。引数は `main` で `nsgo.Run` の前に処理し、そのまま終了してください。
- コマンドが失敗してもアンインストールは続きます。10 秒を超えたコマンドは終了させて続けます。
- アンインストールは `desktop.SetLaunchAtLogin` が作ったログイン項目を削除します。新しいバージョンのインストールでは残ります。
- アンインストールは既定でアプリのデータを残します。特定のファイルやフォルダ全体を削除するには、`%APPDATA%\<id>` からの相対パスを `windows.remove_on_uninstall` に列挙します。ワイルドカード、ドライブ文字、`..` は使えず、スラッシュは `/` を使います。登録されたアンインストーラーは、`/S` のときも含め、`before_uninstall` の後にこれらのエントリを削除します。アップグレードや、以前のインストールフォルダに残されたアンインストーラーは、これらを削除しません。

Windows のビルドと `nsgo dev` は、Common Controls 6 と PerMonitorV2 DPI 認識のためのマニフェストを埋め込みます。アプリが `.syso` で Windows のリソーステーブルを提供する場合は、そのテーブルにマニフェストを自身で含めてください。

## コマンド

アプリと一緒にコマンドラインプログラムを出します。それぞれ Go の main パッケージからビルドします。

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| システム | 置き場所 |
| --- | --- |
| macOS | `Contents/MacOS` に署名して置き、Homebrew の cask が `PATH` にリンクします |
| Windows | `.exe` の横。`windows.path` でフォルダをユーザーの `Path` に加えます |
| Linux | `/opt/<slug>` に置き、`.deb` と Arch のパッケージが `/usr/bin` からリンクします |

`core.App()` はコマンドにアプリの名前とバージョンを渡します。アップデートはアプリと一緒にコマンドを置き換えます。ストア用パッケージにはコマンドは入りません。
