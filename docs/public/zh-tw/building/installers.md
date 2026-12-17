---
title: 安裝程式
description: 磁碟映像、Windows 安裝程式和 Linux 軟體套件，以及隨應用程式發佈的命令列程式。
group: 建置與發佈
order: 83
---

## build 生成什麼

對於桌面目標，`build` 把安裝程式寫入 `dist/releases`：

| 系統 | 安裝程式 |
| --- | --- |
| macOS | 一個 `.dmg`，把應用程式拖進"應用程式"，已簽署並[公證](signing.md#公證) |
| Windows | 一個 `-setup.exe`，為當前使用者安裝，帶開始選單快捷方式和解除安裝程式，配置後會[簽署](signing.md#為-windows-包簽署) |
| Linux | 安裝到 `/opt/<slug>` 的 `.deb` 和 Arch `.pkg.tar.gz`，以及在任何發行版上都能執行的 `.AppImage` |

- `build.installers: false`（或 `-installers=false`）跳過安裝程式；`build.skip_installers: [macos]` 跳過某個系統，比如在掛載磁碟映像會失敗的無介面 Mac 上。
- Windows 安裝程式只用 Go 就能建置，支援應用程式的語言，接受 `/S` 靜默安裝和 `/D=<folder>` 指定目錄。
- AppImage 需要 FUSE，並內嵌供 AppImageUpdate 使用的更新定位資訊；請把它的 `.zsync` 一併上傳。`linux.appimage_update` 可以指向別處。

## 圖片與後設資料

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # 磁碟映像視窗的背景，視窗按它的點尺寸設定大小
  dmg_icon: assets/DMGIcon.png              # 磁碟映像的圖示：.icns 或正方形 PNG
windows:
  installer_icon: assets/Setup.png          # 安裝程式的圖示：.ico 或正方形 PNG
  uninstaller_icon: assets/Uninstall.png    # 解除安裝程式的圖示
```

- 背景圖配一張 `@2x` 版本，在 Retina 屏上保持清晰。左邊四分之一處放應用程式圖示，右邊四分之一處放"應用程式"，請留出位置。
- Linux 軟體包會根據 `linux.summary` 和 `linux.license` 寫出 AppStream 後設資料，讓軟體中心列出應用程式。`linux.share` 中的檔案會安裝到 `/usr/share` 下，比如 shell 補全。

## 在 Windows 上結束與解除安裝

安裝程式和解除安裝程式會像登出時那樣請執行中的應用程式結束，讓它的 `OnQuit` 和 `Cleanup` 函式執行；幾秒後仍未結束的應用程式會被強制結束。會改動系統的應用程式，比如隱藏工作列的，還可以寫明解除安裝程式用哪些參數執行它來恢復原狀：

```yaml
windows:
  before_uninstall: [--restore]  # 解除安裝程式在刪除應用程式之前執行 <name>.exe --restore
  remove_on_uninstall: [cache/pages, session.json]
```

- 命令在應用程式結束之後執行，應用程式沒在執行和使用 `/S` 時也會執行。請在 `main` 裡 `nsgo.Run` 之前處理這個參數，然後結束。
- 命令失敗時解除安裝照常繼續；超過 10 秒會結束命令，再繼續解除安裝。
- 解除安裝會刪除 `desktop.SetLaunchAtLogin` 寫的登入啟動項；安裝新版本時會保留。
- 解除安裝預設保留應用程式資料。要刪除特定檔案或整個目錄，請在 `windows.remove_on_uninstall` 中列出相對於 `%APPDATA%\<id>` 的路徑。請使用正斜線，不能包含萬用字元、磁碟機代號或 `..`。已註冊的解除安裝程式會在 `before_uninstall` 之後刪除這些項目，使用 `/S` 時也會刪除。升級以及留在舊安裝目錄中的解除安裝程式不會動這些項目。

Windows 建置和 `nsgo dev` 會嵌入清單，用於 Common Controls 6 和 PerMonitorV2 DPI 感知。如果你的應用程式在 `.syso` 中提供 Windows 資源表，請自行將清單加入該表。

## 命令

隨應用程式發佈命令列程式，每個來自一個 Go main 套件：

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| 系統 | 位置 |
| --- | --- |
| macOS | 在 `Contents/MacOS` 中並簽署；Homebrew cask 會把它們連結到 `PATH` |
| Windows | 在 `.exe` 旁邊；`windows.path` 把目錄加入使用者的 `Path` |
| Linux | 在 `/opt/<slug>` 中，`.deb` 和 Arch 包從 `/usr/bin` 連結過去 |

`core.App()` 給命令提供應用程式的名稱和版本。更新會和應用程式一起替換它們。商店包不包含命令。
