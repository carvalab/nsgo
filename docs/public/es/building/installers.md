---
title: Instaladores
description: Imágenes de disco, instaladores de Windows y paquetes de Linux, y programas de línea de comandos que se distribuyen con la app.
group: Compilación y publicación
order: 83
---

## Lo que escribe build

Para objetivos de escritorio, `build` escribe instaladores en `dist/releases`:

| Sistema | Instalador |
| --- | --- |
| macOS | Un `.dmg` para arrastrar la app a Aplicaciones, firmado y [notarizado](signing.md#notarizar) |
| Windows | Un `-setup.exe` que instala para el usuario, con un acceso directo en el menú Inicio y un desinstalador, [firmado](signing.md#firmar-paquetes-de-windows) si se configura |
| Linux | Un `.deb` y un `.pkg.tar.gz` de Arch que instalan en `/opt/<slug>`, y un `.AppImage` que funciona en cualquier sitio |

- `build.installers: false` (o `-installers=false`) omite los instaladores; `build.skip_installers: [macos]` omite un sistema, por ejemplo en un Mac sin pantalla donde falla montar una imagen de disco.
- El instalador de Windows se compila solo con Go, habla los idiomas de la app y acepta `/S` para instalaciones silenciosas y `/D=<folder>` para la carpeta.
- El AppImage necesita FUSE e incluye un localizador de actualizaciones para AppImageUpdate; sube su `.zsync` a su lado. `linux.appimage_update` lo apunta a otro sitio.

## Imágenes y metadatos

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- Una versión `@2x` mantiene nítido el fondo de la imagen de disco. Deja espacio para el icono de la app a un cuarto desde la izquierda y para Aplicaciones a un cuarto desde la derecha.
- Los paquetes de Linux escriben metadatos AppStream a partir de `linux.summary` y `linux.license`, para que los centros de software listen la app. Los archivos de `linux.share` se instalan bajo `/usr/share`, como completados de la shell.

## Salir y desinstalar en Windows

El instalador y el desinstalador piden a una app en ejecución que salga, como al cerrar sesión, así que se ejecutan sus funciones `OnQuit` y `Cleanup`; si sigue en ejecución tras unos segundos, se termina. Una app que cambia el sistema, por ejemplo ocultando la barra de tareas, también puede indicar los argumentos con los que el desinstalador la ejecuta para dejarlo como estaba:

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- El comando se ejecuta después de que la app haya salido, también si no estaba en ejecución y con `/S`. Trata el argumento en `main` antes de `nsgo.Run` y termina.
- La desinstalación continúa si el comando falla; a los 10 segundos lo termina.
- Desinstalar elimina la entrada de inicio de sesión que creó `desktop.SetLaunchAtLogin`; instalar una versión nueva la conserva.
- Desinstalar conserva los datos de la app de forma predeterminada. Para eliminar archivos específicos o directorios completos, indica rutas relativas a `%APPDATA%\<id>` en `windows.remove_on_uninstall`. Usa barras diagonales, sin comodines, letras de unidad ni `..`. El desinstalador registrado elimina estas entradas después de `before_uninstall`, incluso con `/S`. Las actualizaciones y los desinstaladores que quedan en una carpeta de instalación anterior no las tocan.

Las compilaciones de Windows y `nsgo dev` incrustan un manifiesto para Common Controls 6 y el reconocimiento de DPI PerMonitorV2. Si tu app proporciona una tabla de recursos de Windows en un `.syso`, incluye el manifiesto en esa tabla tú mismo.

## Comandos

Distribuye programas de línea de comandos junto a la app, cada uno desde un paquete main de Go:

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| Sistema | Dónde van |
| --- | --- |
| macOS | En `Contents/MacOS`, firmados; el cask de Homebrew los enlaza al `PATH` |
| Windows | Junto al `.exe`; `windows.path` pone la carpeta en el `Path` del usuario |
| Linux | En `/opt/<slug>`, enlazados desde `/usr/bin` por el `.deb` y el paquete de Arch |

`core.App()` da a los comandos el nombre y la versión de la app. Las actualizaciones los sustituyen con la app. Los paquetes de tienda no los incluyen.
