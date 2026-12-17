---
title: nsgo.yaml
description: "Die Projektdatei, die jeder Build liest: Ziele, Flags und Tags, Mindestversionen, Icons und der Startbildschirm."
group: Erstellen und veröffentlichen
order: 81
---

## Eine minimale Datei

```yaml
name: Hello
id: dev.example.hello
version: 0.1.0
icon:
  png: assets/Icon.png
build:
  targets: [macos, windows, linux, ios, android_arm64, web]
```

`nsgo` lehnt unbekannte Schlüssel ab, sodass Tippfehler scheitern. Freie Maps wie `apple.info` bleiben offen. Go-Tools können die Datei mit `project.Load(dir)` aus `github.com/nsgo-dev/nsgo/project` lesen.

## Ziele

Ein bloßer Systemname bedeutet alle seine Architekturen: `windows` ist `windows_arm64` und `windows_x64`; `android` ist `android_arm64`, da x86_64 ein NDK braucht. `macos_universal` vereint beide macOS-Architekturen in einer App. `targets.Names()` und `targets.Expand` im Paket `targets` geben Tools dieselbe Tabelle.

## Flags, Tags und Linker-Flags

- `build.tags`: Go-Build-Tags für jeden Build, Test und jede Prüfung.
- `build.release_tags`: zusätzliche Tags für `nsgo build -release` und Store-Builds.
- `build.ldflags`: deine Linker-Flags, etwa `-X main.releaseDate=2026-11-17`. `-ldflags` auf der Kommandozeile ergänzt sie.

`-h` listet jedes Kommandozeilen-Flag. Jeder Build nimmt auch die [Laufzeit-Flags](../debugging.md#flags-jedes-builds) von NSGo.

## Mindestversionen des Systems

Die Untergrenzen sind macOS 13.0, iOS 15.0, tvOS 17.0 und watchOS 26.0. Hebe sie mit `apple.info.LSMinimumSystemVersion` (macOS) oder `apple.info.MinimumOSVersion` (iOS, tvOS, watchOS) an, als Strings in Anführungszeichen wie `"18.0"`.

## Icons

- `icon.png` deckt jedes Ziel ohne eigenes ab.
- `icon.apple` nimmt ein `.icon` aus Icon Composer (Xcode 26) oder ein `.icns`.
- `icon.windows` und `icon.linux` nehmen quadratische PNGs.
- `icon.tvos` nimmt ein `.brandassets` oder ein breites Bild; `icon.watchos` ein kreistaugliches `.icon` oder quadratisches PNG.
- `icon.android.foreground` und `background` ergeben ein adaptives Icon: eine 432-px-Ebene mit dem Logo in den mittleren 264 px. `monochrome` ist die Form, die Android 13 tönt.

Dateien namens `assets/IconWindows.png`, `assets/AppIconTV.*` und so weiter werden standardmäßig übernommen. `dev.icon` setzt ein eigenes Icon für Entwicklungs-Builds.

## Startbildschirm

Ein Hintergrund, ein zentriertes PNG oder beides, auf iOS, Android 12+ und im Web:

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

Im Web erscheint er, während die App lädt, mit einem Fortschrittsbalken in `progress`.

## Unverschlüsseltes HTTP auf Android

`android.uses_cleartext_traffic: true` erlaubt unverschlüsseltes HTTP zu jedem Host; `android.loopback_cleartext: true` nur zu `localhost`, etwa für Video, das die App selbst ausliefert.

## Native Android-Klassen

Liste vorkompilierte Klassen, gebaut mit D8 `--min-api 28`, um eine eigene Android-View aus `core.Native` zu nutzen ([nativer Code](../native-code.md#android)):

```yaml
android:
  classes: [java/BadgeView.jar, java/Helpers.dex]
```

## Alle Schlüssel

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
# windows: { remove_on_uninstall: [cache/pages] }  # das Deinstallationsprogramm löscht diesen Teilbaum unter %APPDATA%\<id> bei der Deinstallation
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
