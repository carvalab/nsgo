---
title: Installer
description: Immagini disco, installer Windows e pacchetti Linux, e programmi da riga di comando distribuiti accanto all'app.
group: Compilazione e rilascio
order: 83
---

## Cosa scrive build

Per i target desktop, `build` scrive gli installer in `dist/releases`:

| Sistema | Installer |
| --- | --- |
| macOS | Un `.dmg` per trascinare l'app in Applicazioni, firmato e [notarizzato](signing.md#notarizzare) |
| Windows | Un `-setup.exe` che installa per l'utente, con collegamento nel menu Start e disinstallatore, [firmato](signing.md#firmare-i-pacchetti-windows) se configurato |
| Linux | Un `.deb` e un `.pkg.tar.gz` Arch che installano in `/opt/<slug>`, e un `.AppImage` che gira ovunque |

- `build.installers: false` (o `-installers=false`) salta gli installer; `build.skip_installers: [macos]` salta un sistema, come su un Mac senza schermo dove montare un'immagine disco fallisce.
- L'installer Windows si compila con il solo Go, parla le lingue dell'app e accetta `/S` per le installazioni silenziose e `/D=<folder>` per la cartella.
- L'AppImage richiede FUSE e incorpora un localizzatore di aggiornamenti per AppImageUpdate; carica il suo `.zsync` accanto. `linux.appimage_update` lo punta altrove.

## Immagini e metadati

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- Un gemello `@2x` mantiene nitido lo sfondo dell'immagine disco. Lascia spazio per l'icona dell'app a un quarto da sinistra e per Applicazioni a un quarto da destra.
- I pacchetti Linux scrivono metadati AppStream da `linux.summary` e `linux.license`, così i centri software elencano l'app. I file in `linux.share` si installano in `/usr/share`, come i completamenti della shell.

## Chiudere e disinstallare su Windows

L'installer e il disinstallatore chiedono a un'app in esecuzione di chiudersi, come al logout, così le sue funzioni `OnQuit` e `Cleanup` vengono eseguite; se è ancora in esecuzione dopo qualche secondo, viene terminata. Un'app che modifica il sistema, per esempio nascondendo la barra delle applicazioni, può anche indicare gli argomenti con cui il disinstallatore la esegue per ripristinare tutto:

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- Il comando viene eseguito dopo la chiusura dell'app, anche se non era in esecuzione e con `/S`. Gestisci l'argomento in `main` prima di `nsgo.Run`, poi esci.
- La disinstallazione prosegue se il comando fallisce; dopo 10 secondi lo termina.
- La disinstallazione rimuove la voce di accesso creata da `desktop.SetLaunchAtLogin`; l'installazione di una nuova versione la mantiene.
- La disinstallazione conserva i dati dell'app per impostazione predefinita. Per eliminare file specifici o intere cartelle, elenca i percorsi relativi a `%APPDATA%\<id>` in `windows.remove_on_uninstall`. Usa barre in avanti, senza caratteri jolly, lettere di unità o `..`. Il disinstallatore registrato rimuove queste voci dopo `before_uninstall`, anche con `/S`. Gli aggiornamenti e i disinstallatori rimasti in una cartella di installazione precedente non le toccano.

Le compilazioni di Windows e `nsgo dev` incorporano un manifest per Common Controls 6 e la consapevolezza DPI di PerMonitorV2. Se la tua app fornisce una tabella di risorse di Windows in un `.syso`, includi tu stesso il manifest in quella tabella.

## Comandi

Distribuisci programmi da riga di comando accanto all'app, ognuno da un package main Go:

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| Sistema | Dove vanno |
| --- | --- |
| macOS | In `Contents/MacOS`, firmati; il cask Homebrew li collega nel `PATH` |
| Windows | Accanto all'`.exe`; `windows.path` mette la cartella nel `Path` dell'utente |
| Linux | In `/opt/<slug>`, collegati da `/usr/bin` dal `.deb` e dal pacchetto Arch |

`core.App()` dà ai comandi nome e versione dell'app. Gli aggiornamenti li sostituiscono insieme all'app. I pacchetti per gli store li escludono.
