---
title: nsgo.yaml
description: "El archivo de proyecto que lee cada compilación: objetivos, opciones y etiquetas, versiones mínimas, iconos y la pantalla de inicio."
group: Compilación y publicación
order: 81
---

## Un archivo mínimo

```yaml
name: Hello
id: dev.example.hello
version: 0.1.0
icon:
  png: assets/Icon.png
build:
  targets: [macos, windows, linux, ios, android_arm64, web]
```

`nsgo` rechaza las claves desconocidas, así que las erratas fallan. Los mapas libres como `apple.info` siguen abiertos. Las herramientas Go pueden leer el archivo con `project.Load(dir)` de `github.com/nsgo-dev/nsgo/project`.

## Objetivos

Un nombre de sistema solo significa todas sus arquitecturas: `windows` es `windows_arm64` y `windows_x64`; `android` es `android_arm64`, porque x86_64 necesita un NDK. `macos_universal` une las dos arquitecturas de macOS en una app. `targets.Names()` y `targets.Expand` del paquete `targets` dan a las herramientas la misma tabla.

## Opciones, etiquetas y opciones del enlazador

- `build.tags`: etiquetas de compilación de Go para cada compilación, prueba y comprobación.
- `build.release_tags`: etiquetas extra para `nsgo build -release` y las compilaciones de tienda.
- `build.ldflags`: tus opciones del enlazador, como `-X main.releaseDate=2026-11-17`. `-ldflags` en la línea de comandos se añade a ellas.

`-h` lista todas las opciones de la línea de comandos. Cada compilación también acepta las [opciones de ejecución](../debugging.md#opciones-de-cualquier-compilación) de NSGo.

## Versiones mínimas del sistema

Los mínimos son macOS 13.0, iOS 15.0, tvOS 17.0 y watchOS 26.0. Súbelos con `apple.info.LSMinimumSystemVersion` (macOS) o `apple.info.MinimumOSVersion` (iOS, tvOS, watchOS), como cadenas entre comillas, como `"18.0"`.

## Iconos

- `icon.png` cubre todos los objetivos sin icono propio.
- `icon.apple` acepta un `.icon` de Icon Composer (Xcode 26) o un `.icns`.
- `icon.windows` e `icon.linux` aceptan PNG cuadrados.
- `icon.tvos` acepta un `.brandassets` o una imagen ancha; `icon.watchos` un `.icon` preparado para círculos o un PNG cuadrado.
- `icon.android.foreground` y `background` crean un icono adaptable: una capa de 432 px con el logo en los 264 px centrales. `monochrome` es la forma que tiñe Android 13.

Los archivos `assets/IconWindows.png`, `assets/AppIconTV.*` y similares se usan por defecto. `dev.icon` fija un icono aparte para las compilaciones de desarrollo.

## Pantalla de inicio

Un fondo, un PNG centrado o ambos, en iOS, Android 12+ y la web:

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

En la web se muestra mientras se descarga la app, con una barra de progreso en `progress`.

## HTTP sin cifrar en Android

`android.uses_cleartext_traffic: true` permite HTTP sin cifrar a cualquier host; `android.loopback_cleartext: true` solo a `localhost`, como para un vídeo que sirve la propia app.

## Clases nativas de Android

Lista clases precompiladas, generadas con D8 `--min-api 28`, para usar una View de Android propia desde `core.Native` ([código nativo](../native-code.md#android)):

```yaml
android:
  classes: [java/BadgeView.jar, java/Helpers.dex]
```

## Todas las claves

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
# windows: { remove_on_uninstall: [cache/pages] }  # elimina este subárbol en %APPDATA%\<id> al desinstalar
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
