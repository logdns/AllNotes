# AllNotes Packages

[AllNotes 官网](https://2sb.org/allnotes/) · [按平台下载](https://2sb.org/allnotes/#download) · [发布说明](https://github.com/logdns/AllNotes/releases/tag/v0.2.1) · [支持开发](https://buymeacoffee.com/logdns)

| 平台 | 下载 v0.2.1 | 安装与限制 |
| --- | --- | --- |
| Windows x64 | [免安装 ZIP](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-windows-x64-portable.zip) · [安装 EXE](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-windows-x64-setup.exe) | 完整解压后双击 AllNotes.exe 或使用向导。两者自签名，Windows 可能显示未知发布者。 |
| macOS Apple Silicon | [DMG](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-macos-arm64.dmg) | 拖入「应用程序」。ad hoc 临时签名，未公证。 |
| Linux x64 | [AppImage](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-linux-x64.AppImage) · [Debian / Ubuntu](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-linux-x64.deb) · [Arch](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-linux-x64.pkg.tar.gz) | 根据发行版选一种。AppImage 需添加可执行权限。 |
| Android ARM64 | [APK](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-android-arm64.apk) | 项目自签名，与旧调试签名不兼容。卸载会删除本地数据，先备份并确认可恢复。 |
| iOS 模拟器 | [Simulator ZIP](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-ios-simulator.zip) | 仅 Xcode 模拟器，不能安装到 iPhone 真机。 |

[SHA256SUMS](https://github.com/logdns/AllNotes/releases/download/v0.2.1/SHA256SUMS) · [构建记录](https://github.com/logdns/AllNotes/releases/download/v0.2.1/BUILD.txt) · [全部版本](https://github.com/logdns/AllNotes/releases)

免安装只省去安装步骤，**数据不跟随 ZIP**。同一系统账户的两个版本使用相同的应用数据目录，请勿同时运行。Windows、Linux 尚未实机验收。

## 如何验证

在下载目录对照 SHA256SUMS 对应行。只需下载你的安装包和清单。GitHub 自动附带的 Source code 是源码，不是程序。

~~~powershell
Get-FileHash .\allnotes-0.2.1-windows-x64-portable.zip -Algorithm SHA256
# 解压后进入 AllNotes.exe 所在目录
(Get-AuthenticodeSignature .\AllNotes.exe).SignerCertificate.GetCertHashString('SHA256')
~~~

第二条适用于 PowerShell 7。Windows 证书指纹（SHA-256）：`6A40B108D9FC3763DEB1E3A7DFC97B803B263FE86DCB6C172EFCF937E980B7C7`。安装程序也可用同一方法检查。自签证书不代表微软认证，SmartScreen 可能提示未知发布者。请勿将该证书加入系统的根证书信任库。不要关闭安全防护。

~~~sh
# macOS
shasum -a 256 allnotes-0.2.1-macos-arm64.dmg
# Linux
sha256sum allnotes-0.2.1-linux-x64.AppImage
~~~

Android 证书 SHA-256：`a0749e40fa13a4d0fe220241093fc3dc570ea8cebcfc2049f2f99d6dedc1aaf0`。可使用 Android SDK 的 `apksigner verify --print-certs` 复核。旧调试包用户请先在另一设备或隔离环境确认备份能恢复。同步快照不含本机提醒或密码。

## macOS 首次打不开？两种解决方法

仅适用于从本项目下载、已核对 SHA-256 且提示“无法验证开发者”的 Apple Silicon 版本。先将应用从 DMG 拖到「应用程序」，尝试启动一次并关闭提示。

1. **系统设置（推荐）**：打开「系统设置 → 隐私与安全性」，在「安全性」区域找到 AllNotes，点「仍要打开」，按提示验证身份。按钮通常在尝试打开后一小时内出现。
2. **访达快捷菜单（旧版 macOS）**：在「应用程序」中按住 Control 点击 AllNotes，选「打开」，在对话框中再次确认「打开」。macOS 15 及以后请使用方法一。

若提示“将损害电脑”、文件损坏、摘要不符或受组织策略限制，请停止并检查来源，不要全局关闭 Gatekeeper。参见 [Apple 官方说明](https://support.apple.com/zh-cn/guide/mac-help/mh40616/mac)。
