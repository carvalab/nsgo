---
title: nsgo.yaml
description: 每次建置都讀取的專案檔案：目標、參數與標籤、最低版本、圖示和啟動畫面。
group: 建置與發佈
order: 81
---

## 最小的檔案

```yaml
name: Hello
id: dev.example.hello
version: 0.1.0
icon:
  png: assets/Icon.png
build:
  targets: [macos, windows, linux, ios, android_arm64, web]
```

`nsgo` 拒絕未知的鍵，所以拼寫錯誤會報錯。`apple.info` 這樣的自由對映保持開放。Go 工具可以用 `github.com/nsgo-dev/nsgo/project` 的 `project.Load(dir)` 讀取這個檔案。

## 目標

只寫系統名錶示它的所有架構：`windows` 是 `windows_arm64` 和 `windows_x64`；`android` 是 `android_arm64`，因為 x86_64 需要 NDK。`macos_universal` 把兩種 macOS 架構合成一個應用程式。`targets` 包的 `targets.Names()` 和 `targets.Expand` 給工具提供同一張表。

## 參數、標籤與連結器參數

- `build.tags`：每次建置、測試和檢查都使用的 Go 建置標籤。
- `build.release_tags`：`nsgo build -release` 和商店建置額外使用的標籤。
- `build.ldflags`：你的連結器參數，比如 `-X main.releaseDate=2026-11-17`。命令列上的 `-ldflags` 會追加到其後。

`-h` 列出所有命令列參數。每個建置也接受 NSGo 的[執行時參數](../debugging.md#所有建置都接受的參數)。

## 最低系統版本

下限是 macOS 13.0、iOS 15.0、tvOS 17.0 和 watchOS 26.0。用 `apple.info.LSMinimumSystemVersion`（macOS）或 `apple.info.MinimumOSVersion`（iOS、tvOS、watchOS）提高，寫成帶引號的字串，比如 `"18.0"`。

## 圖示

- `icon.png` 覆蓋沒有單獨圖示的所有目標。
- `icon.apple` 接受 Icon Composer 的 `.icon`（Xcode 26）或 `.icns`。
- `icon.windows` 和 `icon.linux` 接受正方形 PNG。
- `icon.tvos` 接受 `.brandassets` 或寬幅圖片；`icon.watchos` 接受適合圓形的 `.icon` 或正方形 PNG。
- `icon.android.foreground` 和 `background` 組成自適應圖示：432 px 的圖層，標誌放在中央 264 px 內。`monochrome` 是 Android 13 著色用的形狀。

預設會使用 `assets/IconWindows.png`、`assets/AppIconTV.*` 等檔案。`dev.icon` 為開發建置設定單獨的圖示。

## 啟動畫面

背景色、居中的 PNG 或兩者都有，支援 iOS、Android 12+ 和 Web：

```yaml
launch_screen:
  background: "#F5F1EA"
  image: assets/Launch.png
  progress: "#C2410C"
  dark:
    background: "#201C26"
    image: assets/LaunchDark.png
    progress: "#F2C14E"
```

在 Web 上，它在應用程式下載時顯示，進度條顏色為 `progress`。

## Android 上的明文 HTTP

`android.uses_cleartext_traffic: true` 允許向任何主機傳送明文 HTTP；`android.loopback_cleartext: true` 只允許 `localhost`，比如應用程式自己提供的影片。

## Android 原生類

列出用 D8 `--min-api 28` 預編譯的類，就能在 `core.Native` 中使用自定義 Android View（[原生程式碼](../native-code.md#android)）：

```yaml
android:
  classes: [java/BadgeView.jar, java/Helpers.dex]
```

## 所有鍵

```yaml
name: Hello
id: dev.example.hello   # 應用的 ID；省略時為 dev.nsgo. 加上 name 中的字母和數字
version: 0.1.0
build_number: 1         # CFBundleVersion 和 Android 的 versionCode；省略時由 version 推出
# copyright: © 2026 Example  # Windows 可執行檔案的詳細資訊和安裝程式，以及 macOS 的“關於”面板
# appearance: dark      # 無論系統設定如何，都使用 light 或 dark
# i18n: { dir: locales, source: en, coverage: warn }  # coverage: off 關閉依賴文案的翻譯覆蓋率警告
icon:
  apple: assets/AppIcon.icon  # macOS、iOS 和 watchOS，或僅用於 macOS 的 .icns
  windows: assets/IconWindows.png  # 可選的 Windows 圖示
  linux: assets/IconLinux.png      # 可選的 Linux 圖示
  png: assets/Icon.png        # 其他所有目標
  tvos: assets/AppIconTV.brandassets  # Apple TV 的分層圖示和頂部橫幅，或一張寬圖
  watchos: assets/AppIconWatch.icon   # Apple Watch 自己的圖示，按圓形繪製，或一張方圖
  android:
    png: assets/IconAndroid.png  # 可選點陣圖，也可不配置自適應層
    foreground: assets/IconForeground.png  # Android 自適應圖示：432 畫素，標誌放在中央 264 畫素內
    background: "#1F1F1F"                 # 顏色或方形 PNG
    monochrome: assets/IconMonochrome.png  # 可選：Android 13 主題圖示著色的形狀
dev:
  target: native        # native、web、ios、ios_simulator、tvos、tvos_simulator、watchos、watchos_simulator、android、harmonyos、miniprogram_<平臺> 或 minigame_<平臺>
  hot_reload: true      # false 時只構建一次，不監聽檔案
  # icon: { png: assets/Icon-dev.png }  # 在 dev 構建中替換 icon 的檔案；預設取 assets/*-dev.*
build:
  output: dist
  tags: []              # 應用每次構建、測試和檢查都使用的 Go 構建標籤，例如 timetzdata
  release_tags: [release]  # 釋出構建額外使用的 Go 構建標籤
  ldflags: []           # 應用自己的連結器引數，例如 -X main.releaseDate=2026-11-17
  open: false           # true 時構建後開啟輸出目錄
  installers: true      # false 時不生成磁碟映像、Windows 安裝程式和 Linux 軟體包
  # skip_installers: [macos]  # 不生成所列桌面系統的安裝程式
  jobs: 0               # 同時構建的目標數；0 為 CPU 數的一半，1 為逐個構建
  targets: [macos_arm64, macos_x64, windows_arm64, windows_x64, linux_arm64, linux_x64, ios, ios_simulator, tvos, tvos_simulator, watchos, watchos_simulator, android_arm64, web]
# apple: { sign_in_with_apple: true }  # 「透過 Apple 登入」的授權，用於 iOS、tvOS 和 Mac App Store 構建
# apple: { purchases: true }  # App 內購買所經由的 StoreKit 庫，放進 macOS、iOS 和 tvOS 包
# apple: { privacy: { accessed_apis: { NSPrivacyAccessedAPICategoryDiskSpace: [E174.1] }, tracking: false } }  # 向 PrivacyInfo.xcprivacy 新增應用使用的 API 和跟蹤宣告
# apple: { requires_full_screen: false }  # 讓 iPad 在分屏、側拉和臺前排程中執行 App，支援全部四種方向
# apple: { orientations: [portrait, landscape_left] }  # 全屏 App 在 iPad 上支援的方向
# apple: { multiple_scenes: true }  # 允許在 iPad 上開啟 App 的多個視窗，每個視窗顯示主檢視並有各自的狀態
# apple: { info: { UIBackgroundModes: [audio] } }  # iOS 畫中畫的後臺播放模式
# android: { permissions: [REQUEST_INSTALL_PACKAGES] }  # 執行時所需之外的清單許可權
# android: { recording: true }  # microphone.RecordWAV 錄音所用的麥克風服務，連同 RECORD_AUDIO、前臺服務許可權和 POST_NOTIFICATIONS；從 Android 13 起 RecordWAV 會一併申請後者以顯示錄音通知，使用者拒絕時照常錄音
# android: { background_downloads: true }  # cx.Download 使用的 dataSync 前臺服務
# android: { data_sync: true }  # mobile.StartDataSync 使用的通用 dataSync 前臺服務
# android: { background_motion: true }  # 顯式啟用限時運動 shortService，流還需通知標題
# android: { loopback_cleartext: true }  # 允許 APK 和 App Bundle 透過明文 HTTP 訪問迴環地址
# windows: { command_line: true }  # 新增 <name>.com 控制檯伴侶，把引數和標準流轉給 <name>.exe；store 構建不含
# windows: { publisher: Example Ltd }  # Windows 可執行檔案的詳細資訊、安裝程式和解除安裝項顯示的釋出者；省略時為 windows.store.publisher_name
# windows: { before_uninstall: [--restore] }  # 解除安裝程式在刪除應用程式之前執行 <name>.exe --restore
# windows: { remove_on_uninstall: [cache/pages] }  # 解除安裝程式在解除安裝時刪除 %APPDATA%\<id> 下的這個子樹
# windows: { portable: true }  # 另外單獨發佈執行檔，它在使用者放置的位置自行更新；套件裡不能有其他檔案
# linux: { maintainer: "Jane Doe <jane@example.com>" }  # Linux 軟體包的維護者，省略時為應用名
# linux: { categories: [Office, Dictionary] }  # 應用桌面入口的 freedesktop 選單分類，至少有一個 Office、Utility、Game 這樣的主分類，否則選單把它歸到“其他”；自定義分類以 X- 開頭
# linux: { depends: { deb: [gstreamer1.0-plugins-good], arch: [gst-plugins-good] }, recommends: { deb: [gstreamer1.0-libav], arch: ["gst-libav: H.264 and AAC video"] } }  # .deb 和 Arch 軟體包在 GTK 4 和 WebKitGTK 6 之外還依賴和推薦的包，按 dpkg 或 pacman 的寫法填寫
# release: { github: me/hello }  # 安裝指令碼和自動更新從其 Releases 安裝的 GitHub 倉庫，省略時取 Git 遠端 origin 的；tag_prefix 預設為 v
# updates: { key: <公鑰> }  # 應用按平臺和渠道更新的方式，見“自動更新”
# store: { dir: store }     # 商店列表目錄（按語言存放的 YAML 和 Markdown）
# registries: { "@acme": https://nsgo.acme.example/registry.yaml, "@team": tools/registry.yaml }  # 供 nsgo add @名稱/條目 使用的自定義登錄檔
# plugins: { github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx: { limits: default } }  # go.mod 宣告的、加入 build、dev、check 和 test 的工具及其設定：見“外掛”
# miniprogram: { appid: { wechat: wx0123456789abcdef, alipay: "2021000000000000" }, custom_navigation: false }  # 小程式的設定
# minigame: { appid: { wechat: wx0123456789abcdef }, orientation: landscape, ios_high_performance: false, webgl: false, subpackages: [{ name: levels, resources: [levels], preload: false }] }  # 小遊戲的設定
```
