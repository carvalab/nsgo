---
title: 설치 프로그램
description: 디스크 이미지, Windows 설치 프로그램, Linux 패키지, 그리고 앱과 함께 배포하는 명령줄 프로그램.
group: 빌드와 배포
order: 83
---

## build가 만드는 것

데스크톱 타깃에서 `build`는 설치 프로그램을 `dist/releases`에 씁니다.

| 시스템 | 설치 프로그램 |
| --- | --- |
| macOS | 앱을 응용 프로그램으로 끌어다 놓는 `.dmg`. 서명과 [공증](signing.md#공증) 완료 |
| Windows | 사용자 단위로 설치하며 시작 메뉴 바로 가기와 제거 프로그램이 있는 `-setup.exe`. 설정하면 [서명](signing.md#windows-패키지-서명)됩니다 |
| Linux | `/opt/<slug>`에 설치하는 `.deb`와 Arch `.pkg.tar.gz`, 어떤 배포판에서도 실행되는 `.AppImage` |

- `build.installers: false`(또는 `-installers=false`)는 설치 프로그램을 건너뛰고, `build.skip_installers: [macos]`는 디스크 이미지 마운트가 실패하는 헤드리스 Mac 등에서 한 시스템을 건너뜁니다.
- Windows 설치 프로그램은 Go만으로 빌드되고, 앱의 언어를 쓰며, `/S`로 조용히 설치하고 `/D=<folder>`로 폴더를 정합니다.
- AppImage에는 FUSE가 필요하고 AppImageUpdate용 업데이트 정보를 담습니다. `.zsync`도 함께 올리세요. `linux.appimage_update`로 다른 곳을 가리킬 수 있습니다.

## 그림과 메타데이터

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- 배경 그림에 `@2x` 버전을 두면 Retina에서 선명합니다. 왼쪽 4분의 1에 앱 아이콘, 오른쪽 4분의 1에 응용 프로그램이 오니 자리를 비워 두세요.
- Linux 패키지는 `linux.summary`와 `linux.license`로 AppStream 메타데이터를 써서 소프트웨어 센터에 실립니다. `linux.share`의 파일은 셸 완성 등으로 `/usr/share` 아래에 설치됩니다.

## Windows에서 종료와 제거

설치 프로그램과 제거 프로그램은 로그아웃 때처럼 실행 중인 앱에 종료를 요청하므로 앱의 `OnQuit`과 `Cleanup` 함수가 실행됩니다. 몇 초 뒤에도 실행 중인 앱은 강제로 끝냅니다. 작업 표시줄을 숨기는 것처럼 시스템을 바꾸는 앱은 원래대로 되돌리도록 제거 프로그램이 앱을 실행할 인수도 정할 수 있습니다.

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- 명령은 앱이 종료된 뒤에 실행되며, 앱이 실행 중이 아니거나 `/S`일 때도 실행됩니다. `main`에서 `nsgo.Run` 전에 인수를 처리하고 종료하세요.
- 명령이 실패해도 제거는 계속됩니다. 10초가 넘으면 명령을 끝내고 계속합니다.
- 제거하면 `desktop.SetLaunchAtLogin`이 만든 로그인 항목이 삭제되고, 새 버전을 설치할 때는 유지됩니다.
- 제거는 기본적으로 앱 데이터를 유지합니다. 특정 파일이나 폴더 전체를 삭제하려면 `%APPDATA%\<id>` 기준 상대 경로를 `windows.remove_on_uninstall`에 나열하세요. 슬래시(`/`)를 사용하고, 와일드카드, 드라이브 문자, `..`는 쓰지 마세요. 등록된 제거 프로그램은 `/S`일 때도 `before_uninstall` 뒤에 이 항목들을 삭제합니다. 업그레이드와 이전 설치 폴더에 남은 제거 프로그램은 이 항목들을 건드리지 않습니다.

Windows 빌드와 `nsgo dev`는 Common Controls 6 및 PerMonitorV2 DPI 인식을 위한 매니페스트를 임베드합니다. 앱이 `.syso`에서 Windows 리소스 테이블을 제공하면 그 테이블에 매니페스트를 직접 포함하세요.

## 명령

앱과 함께 명령줄 프로그램을 배포합니다. 각각 Go main 패키지로 빌드합니다.

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| 시스템 | 위치 |
| --- | --- |
| macOS | `Contents/MacOS`에 서명해 두며, Homebrew cask가 `PATH`로 연결합니다 |
| Windows | `.exe` 옆. `windows.path`는 폴더를 사용자의 `Path`에 더합니다 |
| Linux | `/opt/<slug>`에 두고, `.deb`와 Arch 패키지가 `/usr/bin`에서 연결합니다 |

`core.App()`은 명령에 앱의 이름과 버전을 줍니다. 업데이트는 앱과 함께 명령을 바꿉니다. 스토어 패키지에는 명령이 들어가지 않습니다.
