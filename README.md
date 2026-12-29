<p align="center"><img src="brand/small.png" width="96" alt=""></p>

# AllNotes · 本地优先的备忘录

AllNotes 是一款本地优先的跨平台原生备忘录。不用注册，断网也能写。把照片放进旅行计划，给清单设一次性提醒，用标签和关键词找回笔记。默认只保存在本机，需要时再启用 WebDAV、S3 或同步目录。

[AllNotes 官网](https://2sb.org/allnotes/) · [选择下载包](https://2sb.org/allnotes/#download) · [GitHub Releases](https://github.com/logdns/AllNotes/releases/tag/v0.2.1) · [全部截图](docs/GALLERY.md) · [☕ Buy Me a Coffee](https://buymeacoffee.com/logdns)

![macOS 三栏：文件夹、笔记列表与京都旅行清单](docs/screenshots/desktop.png)

## 公开预览版下载

**v0.2.1 是试用版本。** 先备份再更新，笔记和云端快照没有端到端加密。下载后按[校验说明](docs/PACKAGES.md)核对文件和签名。

| 平台 | 下载 v0.2.1 | 安装与限制 |
| --- | --- | --- |
| Windows x64 | [免安装 ZIP](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-windows-x64-portable.zip) · [安装 EXE](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-windows-x64-setup.exe) | 完整解压后双击 AllNotes.exe 或使用向导。两者自签名，Windows 可能显示未知发布者。 |
| macOS Apple Silicon | [DMG](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-macos-arm64.dmg) | 拖入「应用程序」。ad hoc 临时签名，未公证。 |
| Linux x64 | [AppImage](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-linux-x64.AppImage) · [Debian / Ubuntu](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-linux-x64.deb) · [Arch](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-linux-x64.pkg.tar.gz) | 根据发行版选一种。AppImage 需添加可执行权限。 |
| Android ARM64 | [APK](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-android-arm64.apk) | 项目自签名，与旧调试签名不兼容。卸载会删除本地数据，先备份并确认可恢复。 |
| iOS 模拟器 | [Simulator ZIP](https://github.com/logdns/AllNotes/releases/download/v0.2.1/allnotes-0.2.1-ios-simulator.zip) | 仅 Xcode 模拟器，不能安装到 iPhone 真机。 |

[SHA256SUMS](https://github.com/logdns/AllNotes/releases/download/v0.2.1/SHA256SUMS) · [构建记录](https://github.com/logdns/AllNotes/releases/download/v0.2.1/BUILD.txt) · [全部版本](https://github.com/logdns/AllNotes/releases)

免安装只省去安装步骤，**数据不跟随 ZIP**。同一系统账户的两个版本使用相同的应用数据目录，请勿同时运行。Windows、Linux 尚未实机验收。

## macOS 首次打不开？两种解决方法

仅适用于从本项目下载、已核对 SHA-256 且提示“无法验证开发者”的 Apple Silicon 版本。先将应用从 DMG 拖到「应用程序」，尝试启动一次并关闭提示。

1. **系统设置（推荐）**：打开「系统设置 → 隐私与安全性」，在「安全性」区域找到 AllNotes，点「仍要打开」，按提示验证身份。按钮通常在尝试打开后一小时内出现。
2. **访达快捷菜单（旧版 macOS）**：在「应用程序」中按住 Control 点击 AllNotes，选「打开」，在对话框中再次确认「打开」。macOS 15 及以后请使用方法一。

若提示“将损害电脑”、文件损坏、摘要不符或受组织策略限制，请停止并检查来源，不要全局关闭 Gatekeeper。参见 [Apple 官方说明](https://support.apple.com/zh-cn/guide/mac-help/mh40616/mac)。

## 界面预览

| 深色外观 | 专注阅读 | 关键词搜索 |
| --- | --- | --- |
| ![深色编辑](docs/screenshots/dark.png) | ![阅读视图](docs/screenshots/reading.png) | ![搜索工作清单](docs/screenshots/search.png) |

| iOS 列表 | iOS 提醒 | Android 编辑 | Android 存储 |
| --- | --- | --- | --- |
| ![列表](docs/screenshots/list.png) | ![提醒](docs/screenshots/reminder.png) | ![移动编辑](docs/screenshots/android-note.png) | ![存储](docs/screenshots/android-settings.png) |

## 日常操作

- 首次启动有九条可编辑的示例。点方框铅笔新建，输入标题后按回车进入正文。更改写入本机。工具栏可撤销、重做、加粗、高亮、设置小标题、插入清单、表格、引用和图片。
- 点图钉置顶，点书本进入阅读模式。用 **…** 移动到其他文件夹、导出 Markdown。放入最近删除后可恢复，永久删除需要再次确认。
- 输入以空格分隔的 `#标签`，侧栏会收集它们。搜索范围为当前文件夹或筛选结果，匹配标题、文件夹和正文。空格分词，所有词都要出现，支持全半角和大小写归一。按搜索键打开第一条结果。
- 点铃铛选择日期时间，或选择 10 分钟后、1 小时后、明早 9 点，再点保存。提醒只属于当前设备；移到最近删除会取消提醒。按 ⌘ / Ctrl + Shift + R 查看提醒。已到期条目可改期或取消。
- 系统快捷操作提供搜索和查看提醒入口。Apple 设备可在设置中选择开启 Spotlight 标题搜索。**系统搜索默认不收录笔记**。Linux 的提醒要求程序运行，Android 省电模式可能延迟。详见[原生能力矩阵](docs/NATIVE.md)。
- 眼睛图标进入临时演示库，退出时丢弃演示更改。它只是分享屏幕时的遮蔽工具，不是加密或身份验证。太阳图标切换本次运行的外观。支持的桌面窗口可置顶。
- 桌面快捷键：⌘ / Ctrl + N 新建，⌘ / Ctrl + K 搜索，⌘ / Ctrl + 逗号打开设置，Esc 返回。手机在列表左上角进入文件夹页，再点齿轮。
- 默认 **仅本机**。同步配置参见[同步与恢复](docs/SYNC.md)。本机笔记和同步文件不是加密保险箱，请勿将敏感信息放在共享目录。

## 从源码开发

Go 1.27.5（或允许 Go 工具链自动选择的版本）。NSGo CLI 已固定为 go.mod 的 tool，无需全局安装。

```sh
go mod download
go tool nsgo doctor
go tool nsgo dev -target native
go test ./...
```

[版本历史](CHANGELOG.md) · [审计记录](docs/AUDIT.md) · [构建与发布](docs/RELEASE.md) · [公开边界](docs/PUBLICATION.md) · [开发手册](docs/DEVELOPMENT.md) · [品牌素材](brand/README.md)

## 支持小沨

如果 AllNotes 帮你记住了一件重要的事，欢迎[请我喝杯咖啡](https://buymeacoffee.com/logdns)。自愿支持，不解锁功能；应用内链接只在点击后打开浏览器。
