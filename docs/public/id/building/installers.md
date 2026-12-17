---
title: Installer
description: Disk image, installer Windows, dan paket Linux, serta program baris perintah yang dikirim bersama aplikasi.
group: Build dan rilis
order: 83
---

## Yang ditulis build

Untuk target desktop, `build` menulis installer ke `dist/releases`:

| Sistem | Installer |
| --- | --- |
| macOS | `.dmg` untuk menyeret aplikasi ke Applications, bertanda tangan dan [ternotarisasi](signing.md#notarisasi) |
| Windows | `-setup.exe` yang memasang untuk pengguna, dengan pintasan menu Start dan uninstaller, [bertanda tangan](signing.md#menandatangani-paket-windows) bila dikonfigurasi |
| Linux | `.deb` dan `.pkg.tar.gz` Arch yang terpasang di `/opt/<slug>`, serta `.AppImage` yang berjalan di mana saja |

- `build.installers: false` (atau `-installers=false`) melewati installer; `build.skip_installers: [macos]` melewati satu sistem, seperti di Mac tanpa layar tempat mounting disk image gagal.
- Installer Windows di-build dengan Go saja, berbicara dalam bahasa aplikasi, dan menerima `/S` untuk instalasi senyap dan `/D=<folder>` untuk foldernya.
- AppImage butuh FUSE dan menyematkan locator pembaruan untuk AppImageUpdate; unggah `.zsync`-nya di sampingnya. `linux.appimage_update` mengarahkannya ke tempat lain.

## Gambar dan metadata

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- Kembaran `@2x` menjaga latar disk image tetap tajam. Sisakan ruang untuk ikon aplikasi seperempat dari kiri dan Applications seperempat dari kanan.
- Paket Linux menulis metadata AppStream dari `linux.summary` dan `linux.license`, agar pusat perangkat lunak mencantumkan aplikasi. File di `linux.share` terpasang di bawah `/usr/share`, seperti completion shell.

## Keluar dan menghapus instalasi di Windows

Installer dan uninstaller meminta aplikasi yang berjalan untuk keluar, seperti saat logout, sehingga fungsi `OnQuit` dan `Cleanup`-nya berjalan; yang masih berjalan setelah beberapa detik dihentikan. Aplikasi yang mengubah sistem, misalnya menyembunyikan taskbar, juga dapat menyebutkan argumen yang dipakai uninstaller untuk menjalankannya guna mengembalikan keadaan:

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- Perintah berjalan setelah aplikasi keluar, juga ketika aplikasi tidak sedang berjalan dan dengan `/S`. Tangani argumennya di `main` sebelum `nsgo.Run`, lalu keluar.
- Penghapusan tetap berlanjut bila perintah gagal; setelah 10 detik perintah dihentikan.
- Penghapusan menghilangkan entri login yang dibuat `desktop.SetLaunchAtLogin`; memasang versi baru mempertahankannya.
- Penghapusan menyimpan data aplikasi secara default. Untuk menghapus file tertentu atau seluruh direktori, sebutkan path relatif terhadap `%APPDATA%\<id>` di `windows.remove_on_uninstall`. Gunakan garis miring, tanpa wildcard, huruf drive, atau `..`. Uninstaller terdaftar menghapus entri ini setelah `before_uninstall`, bahkan dengan `/S`. Pemutakhiran dan uninstaller yang tertinggal di folder instalasi sebelumnya tidak menyentuhnya.

Build Windows dan `nsgo dev` menyematkan manifest untuk Common Controls 6 dan kesadaran DPI PerMonitorV2. Jika aplikasi Anda menyediakan tabel resource Windows di `.syso`, sertakan sendiri manifest itu di tabel tersebut.

## Perintah

Kirim program baris perintah bersama aplikasi, masing-masing dari paket main Go:

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| Sistem | Lokasinya |
| --- | --- |
| macOS | Di `Contents/MacOS`, bertanda tangan; cask Homebrew menautkannya ke `PATH` |
| Windows | Di samping `.exe`; `windows.path` menaruh foldernya di `Path` pengguna |
| Linux | Di `/opt/<slug>`, ditautkan dari `/usr/bin` oleh `.deb` dan paket Arch |

`core.App()` memberi perintah nama dan versi aplikasi. Pembaruan menggantinya bersama aplikasi. Paket toko tidak menyertakannya.
