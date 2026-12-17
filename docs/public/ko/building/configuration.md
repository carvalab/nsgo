---
title: nsgo.yaml
description: "모든 빌드가 읽는 프로젝트 파일: 타깃, 플래그와 태그, 최소 버전, 아이콘, 시작 화면."
group: 빌드와 배포
order: 81
---

## 가장 작은 파일

```yaml
name: Hello
id: dev.example.hello
version: 0.1.0
icon:
  png: assets/Icon.png
build:
  targets: [macos, windows, linux, ios, android_arm64, web]
```

`nsgo`는 알 수 없는 키를 거부하므로 오타는 오류가 됩니다. `apple.info` 같은 자유로운 맵은 열려 있습니다. Go 도구는 `github.com/nsgo-dev/nsgo/project`의 `project.Load(dir)`로 이 파일을 읽을 수 있습니다.

## 타깃

시스템 이름만 쓰면 그 모든 아키텍처입니다. `windows`는 `windows_arm64`와 `windows_x64`, `android`는 `android_arm64`입니다(x86_64는 NDK가 필요). `macos_universal`은 두 macOS 아키텍처를 앱 하나로 합칩니다. `targets` 패키지의 `targets.Names()`와 `targets.Expand`가 도구에 같은 표를 줍니다.

## 플래그, 태그, 링커 플래그

- `build.tags`: 모든 빌드, 테스트, 검사에 쓰는 Go 빌드 태그.
- `build.release_tags`: `nsgo build -release`와 스토어 빌드에 더하는 태그.
- `build.ldflags`: `-X main.releaseDate=2026-11-17` 같은 자신의 링커 플래그. 명령줄의 `-ldflags`는 여기에 더해집니다.

`-h`는 모든 명령줄 플래그를 보여 줍니다. 모든 빌드는 NSGo의 [실행 시 플래그](../debugging.md#모든-빌드의-플래그)도 받습니다.

## 최소 시스템 버전

하한은 macOS 13.0, iOS 15.0, tvOS 17.0, watchOS 26.0입니다. `apple.info.LSMinimumSystemVersion`(macOS)이나 `apple.info.MinimumOSVersion`(iOS, tvOS, watchOS)으로 `"18.0"`처럼 따옴표 문자열로 올립니다.

## 아이콘

- `icon.png`는 전용 아이콘이 없는 모든 타깃에 쓰입니다.
- `icon.apple`은 Icon Composer `.icon`(Xcode 26)이나 `.icns`를 받습니다.
- `icon.windows`와 `icon.linux`는 정사각형 PNG를 받습니다.
- `icon.tvos`는 `.brandassets`나 가로로 긴 이미지를, `icon.watchos`는 원에 맞는 `.icon`이나 정사각형 PNG를 받습니다.
- `icon.android.foreground`와 `background`는 적응형 아이콘을 만듭니다. 432 px 레이어이며 로고는 가운데 264 px 안에 둡니다. `monochrome`은 Android 13이 색을 입히는 모양입니다.

`assets/IconWindows.png`, `assets/AppIconTV.*` 같은 파일은 기본으로 쓰입니다. `dev.icon`은 개발 빌드용 아이콘을 정합니다.

## 시작 화면

배경색, 가운데 PNG, 또는 둘 다를 iOS, Android 12 이상, 웹에서 보여 줍니다.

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

웹에서는 앱을 내려받는 동안 `progress` 색의 진행 막대와 함께 보입니다.

## Android의 평문 HTTP

`android.uses_cleartext_traffic: true`는 모든 호스트로의 평문 HTTP를 허용하고, `android.loopback_cleartext: true`는 앱이 직접 제공하는 비디오 등을 위해 `localhost`만 허용합니다.

## Android 네이티브 클래스

D8 `--min-api 28`로 미리 빌드한 클래스를 나열하면 `core.Native`에서 직접 만든 Android View를 쓸 수 있습니다([네이티브 코드](../native-code.md#android)).

```yaml
android:
  classes: [java/BadgeView.jar, java/Helpers.dex]
```

## 모든 키

```yaml
name: Hello
id: dev.example.hello   # the bundle ID; without it, dev.nsgo. and the name's letters and digits
version: 0.1.0
build_number: 1         # CFBundleVersion and Android's versionCode; else from version
# copyright: © 2026 Example  # the Windows executable's details and installer, and the macOS About panel
# appearance: dark      # light or dark whatever the system's
# i18n: { dir: locales, source: en, coverage: warn }  # coverage: off allows dependency translations to fall back without a warning
icon:
  apple: assets/AppIcon.icon  # macOS, iOS and watchOS, or an .icns for macOS
  windows: assets/IconWindows.png  # optional Windows artwork
  linux: assets/IconLinux.png      # optional Linux artwork
  png: assets/Icon.png        # every other target
  tvos: assets/AppIconTV.brandassets  # the Apple TV's layered icon and top shelf art, or a wide PNG
  watchos: assets/AppIconWatch.icon   # the Apple Watch's own, drawn in circles, or a square PNG
  android:
    png: assets/IconAndroid.png  # optional bitmap; valid without adaptive layers
    foreground: assets/IconForeground.png  # Android's adaptive icon: 432 px, the logo within the center 264 px
    background: "#1F1F1F"                 # a color or a square PNG
    monochrome: assets/IconMonochrome.png  # optional: the shape Android 13's themed icons tint
dev:
  target: native        # native, web, ios, ios_simulator, tvos, tvos_simulator, watchos, watchos_simulator, android, harmonyos, miniprogram_<platform> or minigame_<platform>
  hot_reload: true      # false builds once, watching no files
  # services: [{name: db, run: docker compose up db, ready: 127.0.0.1:5432}]  # processes dev runs beside the app (debugging.md#services)
  # env: { SERVER_URL: http://localhost:8080 }  # what the apps dev starts on this machine get in their environment
  # icon: { png: assets/Icon-dev.png }  # replaces icon's files in dev's builds; defaults to assets/*-dev.*
build:
  output: dist
  tags: []              # Go build tags every build, test and check of the app takes, such as timetzdata
  release_tags: [release]  # additional Go build tags for release builds
  # allow_resources: [resources/.well-known/]  # exact exceptions to the bundled asset checks
  ldflags: []           # the app's own linker flags, such as -X main.releaseDate=2026-11-17
  open: false           # true opens the output directory after building
  installers: true      # false leaves out the disk image, the Windows installer and the Linux packages
  # skip_installers: [macos]  # omit installers for the listed desktop systems
  jobs: 0               # how many targets build at once; 0 is half the CPUs, 1 one after another
  targets: [macos_arm64, macos_x64, windows_arm64, windows_x64, linux_arm64, linux_x64, ios, ios_simulator, tvos, tvos_simulator, watchos, watchos_simulator, android_arm64, web]
# apple: { sign_in_with_apple: true }  # the Sign in with Apple entitlement, for iOS, tvOS and Mac App Store builds
# apple: { purchases: true }  # StoreKit's library, which in-app purchases go through, in macOS, iOS and tvOS packages
# apple: { privacy: { accessed_apis: { NSPrivacyAccessedAPICategoryDiskSpace: [E174.1] }, tracking: false } }  # add required-reason APIs and tracking declarations to PrivacyInfo.xcprivacy
# apple: { requires_full_screen: false }  # let an iPad run the app in Split View, Slide Over and Stage Manager, in all four orientations
# apple: { orientations: [portrait, landscape_left] }  # the orientations a full-screen app takes on an iPad
# apple: { multiple_scenes: true }  # let an iPad open more than one window of the app, each showing the main view with its own state
# apple: { info: { UIBackgroundModes: [audio] } }  # background playback for iOS Picture in Picture
# android: { permissions: [REQUEST_INSTALL_PACKAGES] }  # manifest permissions beyond the runtime's
# android: { recording: true }  # the microphone service microphone.RecordWAV records in, with RECORD_AUDIO, the foreground-service permissions and POST_NOTIFICATIONS, which RecordWAV asks for so its notification shows from Android 13; a refusal still records
# android: { uses_cleartext_traffic: true }  # allow plain HTTP to any host in the APK and App Bundle
# android: { background_downloads: true }  # dataSync foreground service for cx.Download
# android: { data_sync: true }  # generic dataSync foreground service for mobile.StartDataSync
# android: { background_motion: true }  # explicit finite motion shortService; streams also need a notification title
# android: { loopback_cleartext: true }  # allow plain HTTP to loopback in the APK and App Bundle
# commands: [{ name: hello-cli, package: ./cmd/hello-cli }]  # command-line programs the desktop packages ship beside the app: see Commands
# windows: { command_line: true }  # add <name>.com, a console companion that forwards arguments and streams to <name>.exe; not in store builds
# windows: { path: true }  # the installer puts the app's folder on the user's Path, so consoles find its commands
# windows: { publisher: Example Ltd }  # the company the Windows executable's details, its installer and the uninstall entry name; else windows.store.publisher_name
# windows: { before_uninstall: [--restore] }  # the uninstaller runs <name>.exe --restore before it removes the app
# windows: { remove_on_uninstall: [cache/pages] }  # delete this subtree under %APPDATA%\<id> on uninstall
# windows: { portable: true }  # also release the executable alone, which updates itself where the user put it; the package must hold nothing else
# linux: { maintainer: "Jane Doe <jane@example.com>" }  # the Linux packages' maintainer, else the app's name
# linux: { categories: [Office, Dictionary] }  # the freedesktop menu categories of the app's desktop entry, at least one a main category such as Office, Utility or Game, else menus file it under Other; your own start with X-
# linux: { share: packaging/share }  # files the .deb and Arch package install under /usr/share and the AppImage in its usr/share, such as metainfo/<id>.metainfo.xml or bash-completion/completions/<command>
# linux: { depends: { deb: [gstreamer1.0-plugins-good], arch: [gst-plugins-good] }, recommends: { deb: [gstreamer1.0-libav], arch: ["gst-libav: H.264 and AAC video"] } }  # packages the .deb and Arch package also depend on and recommend, after GTK 4 and WebKitGTK 6, each as dpkg or pacman writes it
# release: { github: me/hello }  # the GitHub repository the install scripts and updates install from, else the Git remote origin's; tag_prefix: v by default
# updates: { key: <public key> }  # how the app updates, by platform and channel: see Updates
# store: { dir: store }           # store listings directory (YAML and Markdown per language)
# registries: { "@acme": https://nsgo.acme.example/registry.yaml, "@team": tools/registry.yaml }  # custom registries for nsgo add @name/item
# plugins: { github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx: { limits: default } }  # tools go.mod declares that join build, dev, check and test, with their settings: see Plugins
# miniprogram: { appid: { wechat: wx0123456789abcdef, alipay: "2021000000000000" }, custom_navigation: false }  # the mini programs'
# minigame: { appid: { wechat: wx0123456789abcdef }, orientation: landscape, ios_high_performance: false, webgl: false, subpackages: [{ name: levels, resources: [levels], preload: false }] }  # the mini games'
```
