<p align="center"><img src="brand/small.png" width="96" alt=""></p>

# AllNotes · 本地优先的跨平台原生备忘录

不用注册，断网也能写。把照片放进旅行计划，给清单设提醒，用文件夹、标签和关键词找回笔记。默认保存在本机，需要时再启用同步。

[软件官网](https://2sb.org/allnotes/) · [下载最新版](https://github.com/logdns/AllNotes/releases/latest) · [文档导航](docs/README.md) · [界面图库](docs/GALLERY.md) · [更新日志](CHANGELOG.md) · [MIT](LICENSE) · [Buy Me a Coffee](https://buymeacoffee.com/logdns)

![macOS 三栏、图文笔记和清单](docs/screenshots/desktop.png)

## 下载 v0.8.0

| 平台 | 下载 | 说明 |
| --- | --- | --- |
| Windows x64 | [安装版](https://github.com/logdns/AllNotes/releases/download/v0.8.0/allnotes-0.8.0-windows-x64-setup.exe) · [免安装 ZIP](https://github.com/logdns/AllNotes/releases/download/v0.8.0/allnotes-0.8.0-windows-x64-portable.zip) | 项目自签名，解压后运行 AllNotes.exe |
| macOS Apple Silicon | [DMG](https://github.com/logdns/AllNotes/releases/download/v0.8.0/allnotes-0.8.0-macos-arm64.dmg) | 临时签名，未公证。[首次打不开？](docs/PACKAGES.md#macos) |
| Linux x64 | [AppImage](https://github.com/logdns/AllNotes/releases/download/v0.8.0/allnotes-0.8.0-linux-x64.AppImage) · [DEB](https://github.com/logdns/AllNotes/releases/download/v0.8.0/allnotes-0.8.0-linux-x64.deb) · [Arch](https://github.com/logdns/AllNotes/releases/download/v0.8.0/allnotes-0.8.0-linux-x64.pkg.tar.gz) | 按发行版选择 |
| Android ARM64 | [APK](https://github.com/logdns/AllNotes/releases/download/v0.8.0/allnotes-0.8.0-android-arm64.apk) | 沿用 v0.2.1 项目签名 |
| iOS Simulator | [ZIP](https://github.com/logdns/AllNotes/releases/download/v0.8.0/allnotes-0.8.0-ios-simulator.zip) | 仅 Xcode 模拟器，不是 iPhone 真机 IPA |

[SHA-256 清单](https://github.com/logdns/AllNotes/releases/download/v0.8.0/SHA256SUMS) · [安装、校验及回退](docs/PACKAGES.md)。升级前退出并备份。Windows 与 Linux 使用 GitHub Actions 托管桌面进行原生 UI 回归，手机使用模拟器；不代表实体设备验收。

## 界面语言与外观

打开 **设置 → 通用 → 语言**。如手机上看不到齿轮，先从列表打开文件夹。选择后立即切换，重启保留。默认简体中文，也可选繁體中文、English、Español、Français、Deutsch、日本語。切换界面不会翻译或改写笔记。

**Change language:** open ⚙ → 通用 (General) → 🌐 语言 (Language). Select your language by its native name. No restart or account required.

「外观」可选跟随系统、浅色或深色。语言和外观只影响当前设备。[首次设置与常见问题](docs/PACKAGES.md#preferences) · [多语言截图](docs/GALLERY.md#languages)

## 整理笔记

- 在列表标题右侧点「选择备忘录」，或长按一条笔记。桌面还可用 ⌘ / Ctrl 点选、Shift 连选。在选择模式下，⌘ / Ctrl + A 全选当前列表，Esc 取消。
- 按文件夹、标签或搜索结果筛选后再全选，可批量置顶、取消置顶、移动或删除。切换文件夹或更改搜索条件会退出选择模式。
- 「最近删除」中可批量恢复或永久删除。删除会取消本机提醒，恢复不会重新设置提醒。永久删除确认后不能撤销。
- 设置分为「通用」「存储与同步」「关于」。从侧栏底部的同步状态可直达同步配置。[查看界面](docs/GALLERY.md)

## 重复提醒

打开笔记，点铃铛 → **重复**。默认只提醒一次，也可选每天、工作日（周一至周五）、周末、每周或每月。保存前会显示下次提醒时间。

- **每周**：可同时勾选周一、周三、周五等多个星期，按同一时间提醒。
- **每月**：选 1–31 日或最后一天。选 31 日会跳过二月和四月；选最后一天，二月会在 28 或 29 日提醒。系统预排未来 6 次，请定期打开应用续排。
- 每条笔记在当前设备保留一条规则，不随笔记同步。再次点铃铛可修改或取消整组提醒。通知隐藏笔记标题和正文。[平台限制与示例](docs/NATIVE.md)

## 更新与启动

- **检查更新**：从 v0.6.0 起，打开「设置 → 通用 → 检查更新」。发现新版后，桌面端点「更新并重启」即可自动下载、验证并安装，无需另存文件。Android 点「安装更新」后按系统提示确认。只读目录、系统托管版本和 iOS 等限制见[安装指南](docs/PACKAGES.md)。v0.5.0 及更早版本仍需手动安装一次。
- **最小化**：桌面端点设置右上角的减号、笔记「更多操作 → 最小化窗口」，或按 ⌘ / Ctrl + M。最小化不会退出程序。
- **关闭窗口**（⌘ / Ctrl + W）：macOS 默认保留应用，点 Dock 图标恢复；Windows、Linux 默认退出。可在「设置 → 通用 → 启动与窗口 → 关闭窗口后继续运行」更改。Windows、Linux 开启后关窗收至托盘；无托盘时改为最小化。
- **退出**（⌘ / Ctrl + Q）：选择「更多操作 → 退出 AllNotes」或「设置 → 关于」中的退出按钮。若本机保存失败会重试；仍失败或正在同步、更新时会先询问。
- **开机自动启动**：在「启动与窗口」开启。可再选「自动启动时最小化」。这两个开关默认关闭，仅作用于本机；手动启动不主动最小化。

![桌面设置、检查更新与登录启动](docs/screenshots/preferences.png)

## 笔记与同步

- 图文编辑、清单、表格、文件拖放、阅读模式、置顶、最近删除与 Markdown 导出。快捷键：⌘ / Ctrl + N 新建，+ K 搜索，+ 逗号打开设置。
- 搜索匹配标题、正文和文件夹；Apple 设备可选择启用 Spotlight 标题索引。点铃铛可为当前笔记添加本机提醒，Linux 需保持应用运行。[原生能力与限制](docs/NATIVE.md)
- 可选 WebDAV、S3、同步目录或 iCloud Drive。桌面版安装 rclone 后，Google Drive 和 Dropbox 可在系统浏览器授权，也可使用已有远端（包括 MEGA）。[各方式设置图解和模拟练习](https://2sb.org/allnotes/rclone/)。
- 「设置 → 存储与同步 → 备份管理」支持在本机或当前目的地创建、下载、导入为新副本及删除备份。笔记与快照没有端到端加密，演示模式不是身份验证。[同步与恢复](docs/SYNC.md)

## 从源码运行

```sh
go mod download
go tool nsgo dev -target native
go test ./...
```

Go 1.27.5 + NSGo 0.8.0。[开发、测试与发布](docs/DEVELOPMENT.md) · [品牌工程](brand/README.md)

本项目采用 [MIT License](LICENSE)，第三方组件使用各自的许可证。若它对你有帮助，欢迎[请小沨喝杯咖啡](https://buymeacoffee.com/logdns)。
