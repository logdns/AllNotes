# 安装、更新与验签

[最新版](https://github.com/logdns/AllNotes/releases/latest) · [所有版本](https://github.com/logdns/AllNotes/releases) · [软件主页](https://2sb.org/allnotes/)

## 选择安装包

1. 在 [Release 附件](https://github.com/logdns/AllNotes/releases/latest) 选择适合设备的架构和包格式，同时下载同版本的 `SHA256SUMS`。不要安装 Actions 中的中间产物。
2. 已有笔记时先停用同步，通过「设置 → 存储与同步 → 查看存储位置」定位笔记库，完全退出后[备份](SYNC.md#备份和隐私)。关窗后可能仍在后台运行。
3. 核对下方摘要和签名，再按平台安装。打开「设置 → 关于」核对版本。升级不会替你迁移云盘账号或服务授权。

## 安装与更新

**首次过渡**：v0.5.0 及以前的程序没有自动安装功能。v0.3.0–0.5.0 可在设置中下载校验，保存后手动安装一次；更早版本从官网下载。

**从 v0.6.0 起**：备份笔记并保存设置，打开「设置 → 通用 → 检查更新」。只在主动检查后连接 GitHub，不上传笔记或同步配置。发现新正式版后点「更新并重启」，不再需要选包、选目录或手动打开安装程序。下载时可取消，安装期间不要强制退出。验证失败时不会安装；请重新检查，仍失败时从「设置 → 关于 → 下载与安装」查看官方包。

- Windows 安装版自动运行安装程序，免安装版原位替换主程序，不改变安装类型。
- macOS 需将应用复制到可写的安装位置后运行，不能从只读 DMG 内直接更新。
- Linux 可替换可写的 AppImage。能识别为官方直接发行且允许提权的 DEB 或 Arch 包经系统授权安装。其他包仍由原包管理器更新。
- Android 官网 APK 点「安装更新」，由系统请求安装来源授权和安装确认。iOS 模拟器不支持应用内安装。

### 首次或手动安装

- **Windows**：使用 `-setup.exe` 或将 `-portable.zip` 完整解压至固定目录。单独的 `-windows-x64.exe` 是免安装版的自动更新文件，不是安装向导。两者使用同一本机用户数据目录，不要同时运行。更换免安装目录前先关闭开机启动，移动后再开启。
- **macOS**：Apple Silicon 设备打开 DMG，将 AllNotes 拖入「应用程序」。升级前退出旧版本。
- **Linux**：根据发行版选 DEB、Arch 或 AppImage。后者需赋予执行权限。若系统不支持最小化，请使用窗口管理器的功能。
- **Android**：保存 ARM64 APK 后在系统文件管理器中打开。签名和 v0.2.1 一致；v0.2.0 调试签名不同，不能直接覆盖。卸载会删除本地数据，请先验证备份。
- **iOS**：只有模拟器 ZIP，不向真机提供下载安装。解压后运行 `xcrun simctl install booted AllNotes.app`。

Linux x64 示例：只执行适用于当前发行版的一组命令。在 Ubuntu 上运行应用需要 GTK 4；Windows 免安装版不等于随身笔记库。

```sh
# Debian / Ubuntu
sudo apt install ./allnotes-0.8.0-linux-x64.deb
# Arch
sudo pacman -U ./allnotes-0.8.0-linux-x64.pkg.tar.gz
# AppImage（不安装到系统）
chmod +x allnotes-0.8.0-linux-x64.AppImage
./allnotes-0.8.0-linux-x64.AppImage
```

<a id="preferences"></a>

## 第一次打开

- 桌面：点左侧齿轮或按 ⌘ / Ctrl + 逗号。手机：从笔记返回列表，点左上角文件夹，再点齿轮。
- 默认简体中文。首个标签页的地球图标是语言选择器，始终使用语言自称。参见[语言对照](README.md#languages)。即使误选语言，也可在同一位置改回。
- 语言和外观选择即时生效。同步表单需要点「保存设置」；不需要同步时保持「仅本机」。
- 界面语言不改写已有内容，包括示例、文件夹、标签、冲突副本名和导入内容。系统启动器快捷入口目前固定为中文，系统对话框、安装程序和部分框架控件可能采用系统语言或英文。通知使用安排时的语言。
- 已保存的选项未生效？确认数据目录可写。语言文件损坏时将回退为简体中文，**不要删除整座笔记库**。

## 如何验证

在下载目录对照 SHA256SUMS 对应行。只需下载你的安装包和清单。GitHub 自动附带的 Source code 是源码，不是程序。

~~~powershell
Get-FileHash .\allnotes-0.8.0-windows-x64-portable.zip -Algorithm SHA256
# 解压后进入 AllNotes.exe 所在目录
(Get-AuthenticodeSignature .\AllNotes.exe).SignerCertificate.GetCertHashString('SHA256')
~~~

第二条适用于 PowerShell 7。Windows 证书指纹（SHA-256）：`6A40B108D9FC3763DEB1E3A7DFC97B803B263FE86DCB6C172EFCF937E980B7C7`。安装程序也可用同一方法检查。自签证书不代表微软认证，SmartScreen 可能提示未知发布者。请勿将该证书加入系统的根证书信任库。不要关闭安全防护。

~~~sh
# macOS
shasum -a 256 allnotes-0.8.0-macos-arm64.dmg
# Linux
sha256sum allnotes-0.8.0-linux-x64.AppImage
~~~

Android 证书 SHA-256：`a0749e40fa13a4d0fe220241093fc3dc570ea8cebcfc2049f2f99d6dedc1aaf0`。可使用 Android SDK 的 `apksigner verify --print-certs` 复核。旧调试包用户请先在另一设备或隔离环境确认备份能恢复。同步快照不含本机提醒或密码。

<a id="macos"></a>

## macOS 首次打不开？两种解决方法

仅适用于从本项目下载、已核对 SHA-256 且提示“无法验证开发者”的 Apple Silicon 版本。先将应用从 DMG 拖到「应用程序」，尝试启动一次并关闭提示。

1. **系统设置（推荐）**：打开「系统设置 → 隐私与安全性」，在「安全性」区域找到 AllNotes，点「仍要打开」，按提示验证身份。按钮通常在尝试打开后一小时内出现。
2. **访达快捷菜单（旧版 macOS）**：在「应用程序」中按住 Control 点击 AllNotes，选「打开」，在对话框中再次确认「打开」。macOS 15 及以后请使用方法一。

若提示“将损害电脑”、文件损坏、摘要不符或受组织策略限制，请停止并检查来源，不要全局关闭 Gatekeeper。参见 [Apple 官方说明](https://support.apple.com/zh-cn/guide/mac-help/mh40616/mac)。


## 回退

v0.7.0 能直接读取旧的单次提醒。较早版本无法读取含重复规则的 `reminders.json`。需要回退时，先在 v0.7.0 备份并取消重复提醒，避免系统继续投递，另存升级前的提醒文件。不要在旧版里覆盖新文件。

停止同步，退出应用并保留当前库副本。从[历史版本](https://github.com/logdns/AllNotes/releases)下载目标版本，核对该版本自己的校验清单，在隔离目录验证兼容备份。不要直接用旧库覆盖远端。参考[备份与恢复](SYNC.md)。
