# 安装、更新与验签

[最新版](https://github.com/logdns/AllNotes/releases/latest) · [所有版本](https://github.com/logdns/AllNotes/releases) · [软件主页](https://2sb.org/allnotes/)

## 更新方法

0.2.1 及更早版本请手动下载一次。自 0.3.0 起，进入「设置 → 检查更新」。只在主动点击后请求 GitHub 最新正式版的 SHA256SUMS。不读取测试版、不上传笔记和个人配置，不自动替换或运行安装包。核对下载内容后，系统会询问保存位置。SHA-256 校验用于发现损坏，不能替代可信发行签名。

- **Windows**：使用安装程序或将 ZIP 完整解压至固定目录。两者使用同一本机用户数据目录，不要同时运行。更换免安装目录前先关闭开机启动，移动后再开启。
- **macOS**：Apple Silicon 设备打开 DMG，将 AllNotes 拖入「应用程序」。升级前退出旧版本。
- **Linux**：根据发行版选 DEB、Arch 或 AppImage。后者需赋予执行权限。若系统不支持最小化，请使用窗口管理器的功能。
- **Android**：保存 ARM64 APK 后在系统文件管理器中打开。签名和 v0.2.1 一致；v0.2.0 调试签名不同，不能直接覆盖。卸载会删除本地数据，请先验证备份。
- **iOS**：只有模拟器 ZIP，不向真机提供下载安装。解压后运行 `xcrun simctl install booted AllNotes.app`。

## 如何验证

在下载目录对照 SHA256SUMS 对应行。只需下载你的安装包和清单。GitHub 自动附带的 Source code 是源码，不是程序。

~~~powershell
Get-FileHash .\allnotes-0.4.0-windows-x64-portable.zip -Algorithm SHA256
# 解压后进入 AllNotes.exe 所在目录
(Get-AuthenticodeSignature .\AllNotes.exe).SignerCertificate.GetCertHashString('SHA256')
~~~

第二条适用于 PowerShell 7。Windows 证书指纹（SHA-256）：`6A40B108D9FC3763DEB1E3A7DFC97B803B263FE86DCB6C172EFCF937E980B7C7`。安装程序也可用同一方法检查。自签证书不代表微软认证，SmartScreen 可能提示未知发布者。请勿将该证书加入系统的根证书信任库。不要关闭安全防护。

~~~sh
# macOS
shasum -a 256 allnotes-0.4.0-macos-arm64.dmg
# Linux
sha256sum allnotes-0.4.0-linux-x64.AppImage
~~~

Android 证书 SHA-256：`a0749e40fa13a4d0fe220241093fc3dc570ea8cebcfc2049f2f99d6dedc1aaf0`。可使用 Android SDK 的 `apksigner verify --print-certs` 复核。旧调试包用户请先在另一设备或隔离环境确认备份能恢复。同步快照不含本机提醒或密码。

<a id="macos"></a>

## macOS 首次打不开？两种解决方法

仅适用于从本项目下载、已核对 SHA-256 且提示“无法验证开发者”的 Apple Silicon 版本。先将应用从 DMG 拖到「应用程序」，尝试启动一次并关闭提示。

1. **系统设置（推荐）**：打开「系统设置 → 隐私与安全性」，在「安全性」区域找到 AllNotes，点「仍要打开」，按提示验证身份。按钮通常在尝试打开后一小时内出现。
2. **访达快捷菜单（旧版 macOS）**：在「应用程序」中按住 Control 点击 AllNotes，选「打开」，在对话框中再次确认「打开」。macOS 15 及以后请使用方法一。

若提示“将损害电脑”、文件损坏、摘要不符或受组织策略限制，请停止并检查来源，不要全局关闭 Gatekeeper。参见 [Apple 官方说明](https://support.apple.com/zh-cn/guide/mac-help/mh40616/mac)。


## 回退

停止同步，退出应用并保留当前库副本。从[历史版本](https://github.com/logdns/AllNotes/releases)下载目标版本，核对该版本自己的校验清单，在隔离目录验证兼容备份。不要直接用旧库覆盖远端。参考[备份与恢复](SYNC.md)。
