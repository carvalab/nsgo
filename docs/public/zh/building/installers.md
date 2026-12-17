---
title: 安装程序
description: 磁盘映像、Windows 安装程序和 Linux 软件包，以及随应用发布的命令行程序。
group: 构建与发布
order: 83
---

## build 生成什么

对于桌面目标，`build` 把安装程序写入 `dist/releases`：

| 系统 | 安装程序 |
| --- | --- |
| macOS | 一个 `.dmg`，把应用拖进"应用程序"，已签名并[公证](signing.md#公证) |
| Windows | 一个 `-setup.exe`，为当前用户安装，带开始菜单快捷方式和卸载程序，配置后会[签名](signing.md#为-windows-包签名) |
| Linux | 安装到 `/opt/<slug>` 的 `.deb` 和 Arch `.pkg.tar.gz`，以及在任何发行版上都能运行的 `.AppImage` |

- `build.installers: false`（或 `-installers=false`）跳过安装程序；`build.skip_installers: [macos]` 跳过某个系统，比如在挂载磁盘映像会失败的无界面 Mac 上。
- Windows 安装程序只用 Go 就能构建，支持应用的语言，接受 `/S` 静默安装和 `/D=<folder>` 指定目录。
- AppImage 需要 FUSE，并内嵌供 AppImageUpdate 使用的更新定位信息；请把它的 `.zsync` 一并上传。`linux.appimage_update` 可以指向别处。

## 图片与元数据

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # 磁盘映像窗口的背景，窗口按它的点尺寸设定大小
  dmg_icon: assets/DMGIcon.png              # 磁盘映像的图标：.icns 或正方形 PNG
windows:
  installer_icon: assets/Setup.png          # 安装程序的图标：.ico 或正方形 PNG
  uninstaller_icon: assets/Uninstall.png    # 卸载程序的图标
```

- 背景图配一张 `@2x` 版本，在 Retina 屏上保持清晰。左边四分之一处放应用图标，右边四分之一处放"应用程序"，请留出位置。
- Linux 软件包会根据 `linux.summary` 和 `linux.license` 写出 AppStream 元数据，让软件中心列出应用。`linux.share` 中的文件会安装到 `/usr/share` 下，比如 shell 补全。

## 在 Windows 上退出与卸载

安装程序和卸载程序会像注销时那样请正在运行的应用退出，让它的 `OnQuit` 和 `Cleanup` 函数运行；几秒后仍未退出的应用会被强制结束。会改动系统的应用，比如隐藏任务栏的，还可以写明卸载程序用哪些参数运行它来恢复原状：

```yaml
windows:
  before_uninstall: [--restore]  # 卸载程序在删除应用之前运行 <name>.exe --restore
  remove_on_uninstall: [cache/pages, session.json]
```

- 命令在应用退出之后运行，应用没在运行和使用 `/S` 时也会运行。请在 `main` 里 `nsgo.Run` 之前处理这个参数，然后退出。
- 命令失败时卸载照常继续；超过 10 秒会结束命令，再继续卸载。
- 卸载会删除 `desktop.SetLaunchAtLogin` 写的登录启动项；安装新版本时会保留。
- 卸载默认保留应用数据。要删除特定文件或整个目录，请在 `windows.remove_on_uninstall` 中列出相对于 `%APPDATA%\<id>` 的路径。请使用正斜杠，不能包含通配符、盘符或 `..`。已注册的卸载程序会在 `before_uninstall` 之后删除这些条目，使用 `/S` 时也会删除。升级以及留在旧安装目录中的卸载程序不会动这些条目。

Windows 构建和 `nsgo dev` 会嵌入一个清单，用于 Common Controls 6 和 PerMonitorV2 DPI 感知。如果你的应用在 `.syso` 中提供 Windows 资源表，请自行把清单加入该表。

## 命令

随应用发布命令行程序，每个来自一个 Go main 包：

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| 系统 | 位置 |
| --- | --- |
| macOS | 在 `Contents/MacOS` 中并签名；Homebrew cask 会把它们链接到 `PATH` |
| Windows | 在 `.exe` 旁边；`windows.path` 把目录加入用户的 `Path` |
| Linux | 在 `/opt/<slug>` 中，`.deb` 和 Arch 包从 `/usr/bin` 链接过去 |

`core.App()` 给命令提供应用的名称和版本。更新会和应用一起替换它们。商店包不包含命令。
