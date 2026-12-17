---
title: Trình cài đặt
description: Ảnh đĩa, trình cài đặt Windows và gói Linux, cùng chương trình dòng lệnh đi kèm ứng dụng.
group: Xây dựng và phát hành
order: 83
---

## build ghi ra gì

Với target máy tính, `build` ghi trình cài đặt vào `dist/releases`:

| Hệ thống | Trình cài đặt |
| --- | --- |
| macOS | Một `.dmg` để kéo ứng dụng vào Applications, đã ký và [công chứng](signing.md#công-chứng) |
| Windows | Một `-setup.exe` cài cho người dùng, có lối tắt trong menu Start và trình gỡ cài đặt, [đã ký](signing.md#ký-gói-windows) khi được cấu hình |
| Linux | Một `.deb`, một `.pkg.tar.gz` của Arch cài vào `/opt/<slug>`, và một `.AppImage` chạy ở mọi nơi |

- `build.installers: false` (hoặc `-installers=false`) bỏ qua trình cài đặt; `build.skip_installers: [macos]` bỏ qua một hệ thống, như trên Mac không màn hình nơi việc gắn ảnh đĩa thất bại.
- Trình cài đặt Windows build chỉ bằng Go, nói các ngôn ngữ của ứng dụng, và nhận `/S` để cài im lặng và `/D=<folder>` cho thư mục.
- AppImage cần FUSE và nhúng bộ định vị cập nhật cho AppImageUpdate; tải `.zsync` của nó lên cạnh nó. `linux.appimage_update` trỏ nó sang nơi khác.

## Hình ảnh và siêu dữ liệu

```yaml
macos:
  dmg_background: assets/DMGBackground.png  # the disk image's window, which takes its size in points
  dmg_icon: assets/DMGIcon.png              # the disk image's icon: an .icns or a square PNG
windows:
  installer_icon: assets/Setup.png          # the setup program's icon: an .ico or a square PNG
  uninstaller_icon: assets/Uninstall.png    # the uninstaller's
```

- Một bản `@2x` giữ nền ảnh đĩa sắc nét. Chừa chỗ cho icon ứng dụng ở một phần tư từ trái và Applications ở một phần tư từ phải.
- Gói Linux ghi siêu dữ liệu AppStream từ `linux.summary` và `linux.license`, để trung tâm phần mềm liệt kê ứng dụng. Tệp trong `linux.share` được cài vào `/usr/share`, như completion của shell.

## Thoát và gỡ cài đặt trên Windows

Trình cài đặt và trình gỡ cài đặt yêu cầu ứng dụng đang chạy thoát, như khi đăng xuất, nên các hàm `OnQuit` và `Cleanup` của nó được chạy; ứng dụng vẫn chạy sau vài giây sẽ bị kết thúc. Ứng dụng thay đổi hệ thống, chẳng hạn ẩn thanh tác vụ, cũng có thể nêu các tham số mà trình gỡ cài đặt dùng để chạy nó nhằm khôi phục lại:

```yaml
windows:
  before_uninstall: [--restore]  # the uninstaller runs <name>.exe --restore before it removes the app
  remove_on_uninstall: [cache/pages, session.json]
```

- Lệnh chạy sau khi ứng dụng đã thoát, kể cả khi ứng dụng không chạy và với `/S`. Hãy xử lý tham số trong `main` trước `nsgo.Run` rồi thoát.
- Việc gỡ cài đặt vẫn tiếp tục khi lệnh thất bại; sau 10 giây lệnh sẽ bị kết thúc.
- Gỡ cài đặt sẽ xóa mục khởi động cùng đăng nhập do `desktop.SetLaunchAtLogin` tạo; cài phiên bản mới thì giữ lại.
- Gỡ cài đặt mặc định giữ lại dữ liệu của ứng dụng. Để xóa các tệp cụ thể hoặc toàn bộ thư mục, hãy liệt kê các đường dẫn tương đối với `%APPDATA%\<id>` trong `windows.remove_on_uninstall`. Dùng dấu gạch chéo xuôi, không dùng ký tự đại diện, chữ cái ổ đĩa hay `..`. Trình gỡ cài đặt đã đăng ký sẽ xóa các mục này sau `before_uninstall`, kể cả với `/S`. Các lần nâng cấp và trình gỡ cài đặt còn sót trong thư mục cài đặt trước không động đến chúng.

Bản build Windows và `nsgo dev` nhúng một manifest cho Common Controls 6 và nhận thức DPI PerMonitorV2. Nếu ứng dụng của bạn cung cấp bảng tài nguyên Windows trong tệp `.syso`, hãy tự đưa manifest vào bảng đó.

## Lệnh

Cung cấp chương trình dòng lệnh cạnh ứng dụng, mỗi chương trình từ một package main của Go:

```yaml
commands:
  - name: hello-cli             # the file's name, hello-cli.exe on Windows
    package: ./cmd/hello-cli    # a main package, built for each desktop target with CGO_ENABLED=0 and build.tags
    ldflags: [-X main.channel=beta]  # its own linker flags, after build.ldflags
windows:
  path: true                    # the installer puts the app's folder on the user's Path
```

| Hệ thống | Đặt ở đâu |
| --- | --- |
| macOS | Trong `Contents/MacOS`, đã ký; Homebrew cask liên kết chúng vào `PATH` |
| Windows | Cạnh `.exe`; `windows.path` đưa thư mục vào `Path` của người dùng |
| Linux | Trong `/opt/<slug>`, được `.deb` và gói Arch liên kết từ `/usr/bin` |

`core.App()` cho lệnh tên và phiên bản của ứng dụng. Cập nhật thay chúng cùng ứng dụng. Gói cửa hàng không chứa chúng.
