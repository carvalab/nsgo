---
title: Installeurs
description: Images disque, installeurs Windows et paquets Linux, et programmes en ligne de commande livrés avec l'application.
group: Compilation et publication
order: 83
---

## Ce qu'écrit build

Pour les cibles de bureau, `build` écrit des installeurs dans `dist/releases` :

| Système | Installeur |
| --- | --- |
| macOS | Un `.dmg` pour glisser l'application dans Applications, signé et [notarisé](signing.md#notariser) |
| Windows | Un `-setup.exe` qui installe pour l'utilisateur, avec un raccourci dans le menu Démarrer et un désinstalleur, [signé](signing.md#signer-les-paquets-windows) si configuré |
| Linux | Un `.deb`, un `.pkg.tar.gz` Arch qui s'installent dans `/opt/<slug>`, et un `.AppImage` qui tourne partout |

- `build.installers: false` (ou `-installers=false`) omet les installeurs ; `build.skip_installers: [macos]` omet un système, comme sur un Mac sans écran où le montage d'une image disque échoue.
- L'installeur Windows se compile avec Go seul, parle les langues de l'application, et accepte `/S` pour les installations silencieuses et `/D=<folder>` pour le dossier.
- L'AppImage demande FUSE et embarque un localisateur de mise à jour pour AppImageUpdate ; téléversez son `.zsync` à côté. `linux.appimage_update` le dirige ailleurs.

## Images et métadonnées

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- Un jumeau `@2x` garde net le fond de l'image disque. Laissez de la place pour l'icône de l'application à un quart depuis la gauche et pour Applications à un quart depuis la droite.
- Les paquets Linux écrivent des métadonnées AppStream depuis `linux.summary` et `linux.license`, pour que les logithèques listent l'application. Les fichiers de `linux.share` s'installent sous `/usr/share`, comme les complétions de shell.

## Quitter et désinstaller sous Windows

L'installeur et le désinstalleur demandent à une application en cours de quitter, comme à la déconnexion, si bien que ses fonctions `OnQuit` et `Cleanup` s'exécutent ; si elle tourne encore après quelques secondes, elle est arrêtée. Une application qui modifie le système, par exemple en masquant la barre des tâches, peut aussi indiquer les arguments avec lesquels le désinstalleur la lance pour tout remettre en place :

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- La commande s'exécute une fois l'application quittée, même si elle ne tournait pas et avec `/S`. Traitez l'argument dans `main` avant `nsgo.Run`, puis quittez.
- La désinstallation continue si la commande échoue ; au bout de 10 secondes, elle l'arrête.
- La désinstallation supprime l'entrée d'ouverture de session créée par `desktop.SetLaunchAtLogin` ; l'installation d'une nouvelle version la garde.
- La désinstallation conserve les données de l'application par défaut. Pour supprimer des fichiers précis ou des répertoires entiers, indiquez des chemins relatifs à `%APPDATA%\<id>` dans `windows.remove_on_uninstall`. Utilisez des barres obliques, sans caractères génériques, lettres de lecteur ni `..`. Le désinstalleur enregistré supprime ces entrées après `before_uninstall`, même avec `/S`. Les mises à jour et les désinstalleurs laissés dans un dossier d'installation précédent n'y touchent pas.

Les compilations Windows et `nsgo dev` embarquent un manifeste pour Common Controls 6 et la prise en charge DPI PerMonitorV2. Si votre application fournit une table de ressources Windows dans un `.syso`, incluez vous-même le manifeste dans cette table.

## Commandes

Livrez des programmes en ligne de commande à côté de l'application, chacun depuis un package main Go :

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| Système | Où ils vont |
| --- | --- |
| macOS | Dans `Contents/MacOS`, signés ; le cask Homebrew les lie dans le `PATH` |
| Windows | À côté du `.exe` ; `windows.path` place le dossier dans le `Path` de l'utilisateur |
| Linux | Dans `/opt/<slug>`, liés depuis `/usr/bin` par le `.deb` et le paquet Arch |

`core.App()` donne aux commandes le nom et la version de l'application. Les mises à jour les remplacent avec l'application. Les paquets de store les omettent.
