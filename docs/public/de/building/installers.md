---
title: Installer
description: Disk-Images, Windows-Setups und Linux-Pakete sowie Kommandozeilenprogramme, die neben der App ausgeliefert werden.
group: Erstellen und veröffentlichen
order: 83
---

## Was build schreibt

Für Desktop-Ziele schreibt `build` Installer nach `dist/releases`:

| System | Installer |
| --- | --- |
| macOS | Ein `.dmg` zum Ziehen der App in Programme, signiert und [notarisiert](signing.md#notarisieren) |
| Windows | Ein `-setup.exe`, das für den Nutzer installiert, mit Startmenü-Verknüpfung und Deinstallationsprogramm, [signiert](signing.md#windows-pakete-signieren), wenn konfiguriert |
| Linux | Ein `.deb` und ein Arch-`.pkg.tar.gz`, die nach `/opt/<slug>` installieren, und ein `.AppImage`, das überall läuft |

- `build.installers: false` (oder `-installers=false`) überspringt Installer; `build.skip_installers: [macos]` überspringt ein System, etwa auf einem Mac ohne Bildschirm, wo das Einhängen eines Disk-Images scheitert.
- Das Windows-Setup baut allein mit Go, spricht die Sprachen der App und nimmt `/S` für stille Installationen und `/D=<folder>` für den Ordner.
- Das AppImage braucht FUSE und bettet einen Update-Locator für AppImageUpdate ein; lade seine `.zsync` daneben hoch. `linux.appimage_update` richtet ihn woandershin.

## Bilder und Metadaten

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- Ein `@2x`-Zwilling hält den Hintergrund des Disk-Images scharf. Lass Platz für das App-Icon ein Viertel von links und für Programme ein Viertel von rechts.
- Linux-Pakete schreiben AppStream-Metadaten aus `linux.summary` und `linux.license`, damit Software-Center die App listen. Dateien in `linux.share` werden unter `/usr/share` installiert, etwa Shell-Vervollständigungen.

## Beenden und Deinstallieren unter Windows

Setup und Deinstallationsprogramm bitten eine laufende App wie beim Abmelden, sich zu beenden, sodass ihre `OnQuit`- und `Cleanup`-Funktionen laufen; läuft sie nach einigen Sekunden noch, wird sie beendet. Eine App, die das System verändert, etwa die Taskleiste ausblendet, kann außerdem die Argumente nennen, mit denen das Deinstallationsprogramm sie startet, um alles zurückzusetzen:

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- Der Befehl läuft, nachdem sich die App beendet hat, auch wenn sie nicht lief und mit `/S`. Behandle das Argument in `main` vor `nsgo.Run` und beende dann.
- Die Deinstallation geht weiter, wenn der Befehl scheitert; nach 10 Sekunden wird er beendet.
- Die Deinstallation entfernt den Anmeldeeintrag, den `desktop.SetLaunchAtLogin` angelegt hat; die Installation einer neuen Version behält ihn.
- Die Deinstallation behält App-Daten standardmäßig. Um bestimmte Dateien oder ganze Ordner zu löschen, liste Pfade relativ zu `%APPDATA%\<id>` in `windows.remove_on_uninstall` auf. Verwende Schrägstriche, ohne Platzhalter, Laufwerksbuchstaben oder `..`. Das registrierte Deinstallationsprogramm entfernt diese Einträge nach `before_uninstall`, auch mit `/S`. Upgrades und Deinstallationsprogramme, die in einem früheren Installationsordner zurückblieben, lassen sie unberührt.

Windows-Builds und `nsgo dev` betten ein Manifest für Common Controls 6 und PerMonitorV2-DPI-Awareness ein. Wenn deine App eine Windows-Ressourcentabelle in einer `.syso`-Datei bereitstellt, nimm das Manifest selbst in diese Tabelle auf.

## Befehle

Liefere Kommandozeilenprogramme neben der App aus, jedes aus einem Go-main-Paket:

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| System | Wohin sie kommen |
| --- | --- |
| macOS | In `Contents/MacOS`, signiert; der Homebrew-Cask verlinkt sie in den `PATH` |
| Windows | Neben die `.exe`; `windows.path` legt den Ordner in den `Path` des Nutzers |
| Linux | Nach `/opt/<slug>`, verlinkt aus `/usr/bin` durch `.deb` und Arch-Paket |

`core.App()` gibt Befehlen Namen und Version der App. Updates ersetzen sie mit der App. Store-Pakete lassen sie weg.
