# AllNotes 开发手册与架构决策 ADR-001

## 选择：NSGo 0.8.0 + Go

核心需求是五端、中文输入和结构化编辑、离线写入、可替换的存储协议。优先选择能共用业务层、减少原生桥接和跨语言调试的路径。以下是官方能力对照，不是同机性能实测。

| 候选 | 符合需求的能力 | 取舍 |
|---|---|---|
| [MyGo](https://mygo.run/zh)，1.0.0-beta.18 | Go；[五端原生 GPU UI 或 WebView](https://mygo.run/docs/mobile.md)；有[富文本](https://mygo.run/docs/ui/rich-text-editor.md)、SQLite 和文档 API | 若主目标变成复用 Web 编辑器或自绘一致性，优先复评。当前更偏向平台视图与同一套 Go UI，不需要额外前端。 |
| [Native Shell](https://nsh.dev/)，0.11.1 | Rust 核心、TSX 或 Rust、五端系统视图；[RichEditor](https://nsh.dev/elements/rich-editor.md) 有 schema、事务、插件 | Rust 团队有吸引力；其 TSX 不等于 React，不能假定浏览器编辑器插件可直接迁入。本项目可直接用 Go 写同步，无需做 Rust/TSX 服务接口。 |
| [NSGo](https://nsgo.dev/zh/)，0.8.0 | Go 编写 UI 和业务，Apple 平台 AppKit/UIKit，Android Views，Windows Direct2D/DirectWrite，Linux GTK 4/Pango；[文件与安全存储](https://nsgo.dev/docs/files.md)、[打包配置](https://nsgo.dev/docs/building/configuration.md)、[笔记教程](https://nsgo.dev/docs/tutorials/notes.md) | 本轮选择。实际构建了五个目标，验证了原生窗口、手机模拟器和富文本输入。框架仍是 0.x，需锁定版本、保留迁移样本。富文本是框架控件，不是五套系统自带 Notes。 |

这不是三个框架的通用排名。未测三者的大文档速度、内存或输入法差异，不引用各自营销页的数字作横向结论。

## 模块与数据流

- `main.go`：窗口、根作用域、宽度断点、命令、筛选、示例、编辑后保存。≥1010 pt 三栏，760–1009 pt 导航栏和列表互换，<760 pt 逐页导航。全屏阅读隐藏导航。
- `panes.go`：语义颜色、图标按钮、文件夹、标签、搜索、日期分组和置顶。颜色默认跟随系统。图标使用 NSGo 提供的 Lucide；构建包内含依赖声明。
- `editor.go`：每次切换笔记创建独立的富文本会话，正文 JSON 为编辑源，纯文本仅用于检索和摘要。图片内嵌，内置插画通过本地标识解析；不从同步文档中的远端图片 URL 自动取图。导出 Markdown 不承诺所有扩展样式无损。
- `internal/book`：库文件、版本向量、并发冲突副本。与 UI 无依赖。写入同目录临时文件 → Sync → Close → Rename；读取失败不覆盖原件。
- `native.go`：设备偏好、系统快捷入口回调、异步维护 Spotlight 标题索引；`reminders.go`：本机日期选择、权限和计划通知；`internal/book/search.go`：NFKC 归一与多词搜索。详见[平台能力矩阵](NATIVE.md)。
- `sync.go`：设置、系统凭据、计时、互斥、错误状态。只在 UI 作用域修改内存库；同步前克隆，I/O 在 goroutine，完成后 Post 到 UI 再合并，保留网络等待期间的新修改。
- `internal/syncer`：Store 抽象、目录、WebDAV、S3、rclone。增加供应商需实现 List/Read/Write，补配置验证、权限说明、错误与双端测试。不要在适配器里决定冲突策略。
- `brand/`：源图层、PNG、字标和导出脚本。应用标识和平台权限在 `nsgo.yaml`。

## 构建、测试与签名

推荐在 macOS + Xcode 上完成完整矩阵。Android 安装 SDK、JDK 并配置 Android 工具路径。以 `go tool nsgo doctor` 的结果为准。

```sh
go test -race -count=1 ./...
go tool nsgo check -target macos_arm64,windows_x64,linux_x64,ios_simulator,android_arm64
go tool nsgo test -target macos -run 'TestWorkspace|TestDesktopViews|TestDemoIsolation|TestCompact' .
# 先启动一个本机可用的 iPhone 模拟器
go tool nsgo test -target ios_simulator -device 'iPhone 18 Pro' -run TestCompact .
# 准备独立的签名材料后才运行（见发布手册）
bash scripts/package-preview.sh
```

单平台可改为 `go tool nsgo build -target windows_x64` 等。测试使用临时目录，不读取个人库。macOS 原生输入测试要在已解锁的 GUI 会话中运行，不要加 -offscreen。自动同步、通知、索引和凭据测试依赖虚拟时钟或替身，只在普通 go test 运行。UI 截图由 nsgotest 保存到 .nsgo/test/screenshots/。

使用[发布手册](RELEASE.md)安装扫描器、核验 SHA、清点资产和发布预览版。

**正式发布前**：将 app.allnotes.notes 替换为实际持有的反向域名标识，在分发前固定；发布后改 ID 需要迁移存储和钥匙串。为 iOS 配置开发团队、唯一 Bundle ID、证书与 profile，使用 `-target ios`。macOS 需 Developer ID 与公证，Windows 使用受信任代码签名，Android 确认项目签名密钥备份与商店升级策略。不要把签名材料放入仓库。参阅 [NSGo 签名说明](https://nsgo.dev/docs/building/signing.md)。

## 预览版限制与下一步验收

1. 现为小型库方案，写操作同步重写整份 JSON，大图和长文档可能造成输入卡顿。优先迁移到事务型存储、单独附件和全文索引；迁移前先备份，保留旧版导入测试。
2. 用实际设备测 IME 组合输入、粘贴截图、拖图、键盘避让、屏幕阅读器、深色高对比、移动端目录授权跨重启和弱网。界面测试不能替代这些验收。
3. 目前同步测试覆盖临时目录双设备、损坏文件、并发、HTTPS 模拟 DAV/S3、自动防抖；未接入用户真实云账号。发布前验证真实服务的权限、断线重试、限流和远端文件版本恢复。
4. 未来移动端可按平台接 OAuth + PKCE、云盘原生 SDK 以及系统后台调度。当前不具备移动端全部服务直连、端到端加密、实时协作或无人值守后台常驻能力。
