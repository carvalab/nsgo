---
title: Установщики
description: Образы дисков, установщики Windows и пакеты Linux, а также консольные программы, поставляемые рядом с приложением.
group: Сборка и выпуск
order: 83
---

## Что пишет build

Для компьютерных целей `build` пишет установщики в `dist/releases`:

| Система | Установщик |
| --- | --- |
| macOS | `.dmg`, чтобы перетащить приложение в «Программы», подписанный и [нотаризованный](signing.md#нотаризация) |
| Windows | `-setup.exe`, устанавливающий для пользователя, с ярлыком в меню «Пуск» и деинсталлятором, [подписанный](signing.md#подпись-пакетов-windows), если настроено |
| Linux | `.deb` и `.pkg.tar.gz` для Arch, устанавливающиеся в `/opt/<slug>`, и `.AppImage`, работающий везде |

- `build.installers: false` (или `-installers=false`) пропускает установщики; `build.skip_installers: [macos]` пропускает одну систему, например на Mac без экрана, где не удаётся смонтировать образ диска.
- Установщик Windows собирается одним Go, говорит на языках приложения и принимает `/S` для тихой установки и `/D=<folder>` для папки.
- AppImage нужен FUSE, и он встраивает адрес обновлений для AppImageUpdate; загрузите его `.zsync` рядом. `linux.appimage_update` направляет его в другое место.

## Картинки и метаданные

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- Двойник `@2x` сохраняет чёткость фона образа диска. Оставьте место для значка приложения на четверти от левого края и для «Программ» — на четверти от правого.
- Пакеты Linux пишут метаданные AppStream из `linux.summary` и `linux.license`, чтобы центры приложений показывали приложение. Файлы из `linux.share` устанавливаются в `/usr/share`, например автодополнения оболочки.

## Выход и удаление в Windows

Установщик и деинсталлятор просят запущенное приложение завершиться, как при выходе из системы, поэтому его функции `OnQuit` и `Cleanup` выполняются; если через несколько секунд оно ещё работает, его завершают принудительно. Приложение, которое меняет систему, например скрывает панель задач, может также указать аргументы, с которыми деинсталлятор запустит его, чтобы всё вернуть:

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- Команда выполняется после завершения приложения, в том числе когда оно не было запущено и с `/S`. Обработайте аргумент в `main` до `nsgo.Run` и завершитесь.
- Удаление продолжается, если команда завершилась с ошибкой; через 10 секунд оно прерывает её.
- Удаление убирает запись автозапуска, созданную `desktop.SetLaunchAtLogin`; установка новой версии её сохраняет.
- Удаление по умолчанию сохраняет данные приложения. Чтобы удалить отдельные файлы или целые каталоги, перечислите пути относительно `%APPDATA%\<id>` в `windows.remove_on_uninstall`. Используйте прямые косые черты, без шаблонов, букв дисков и `..`. Зарегистрированный деинсталлятор удаляет эти пункты после `before_uninstall`, даже с `/S`. Обновления и деинсталляторы, оставшиеся в прежнем каталоге установки, их не трогают.

Сборки для Windows и `nsgo dev` встраивают манифест для Common Controls 6 и осведомлённости о DPI PerMonitorV2. Если ваше приложение предоставляет таблицу ресурсов Windows в `.syso`, включите манифест в эту таблицу сами.

## Команды

Поставляйте консольные программы рядом с приложением, каждую из пакета main на Go:

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| Система | Куда они попадают |
| --- | --- |
| macOS | В `Contents/MacOS`, подписанные; Homebrew cask добавляет ссылки на них в `PATH` |
| Windows | Рядом с `.exe`; `windows.path` добавляет папку в `Path` пользователя |
| Linux | В `/opt/<slug>`, со ссылками из `/usr/bin` от `.deb` и пакета Arch |

`core.App()` даёт командам имя и версию приложения. Обновления заменяют их вместе с приложением. Пакеты для магазинов их не включают.
