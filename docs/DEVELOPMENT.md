# 开发、验证与发布

## 本地运行

使用 Go 1.27.5 和 `go.mod` 固定的 NSGo 0.8.0。普通开发不需要签名私钥，也不需要云盘账号。使用独立的操作系统测试账户运行开发版，避免与正式版共用数据。

```sh
git clone https://github.com/logdns/AllNotes.git
cd AllNotes
go mod download
go tool nsgo doctor
go test -count=1 ./...
go tool nsgo dev -target native
```

Windows、Linux、macOS 在各自桌面上运行原生 UI 测试。Linux 需图形会话、GTK 4 与中文字体；无显示器的 CI 使用 Xvfb 和 Openbox。Apple 目标需要带对应 SDK 的 Xcode；Android 测试需 Android SDK、JDK 17 和已授权的测试设备或模拟器。

## 代码结构

Go 1.27.5，NSGo 0.8.0 固定在 go.mod。应用级入口创建主窗口，以便桌面平台提供登录启动服务。运行 `go tool nsgo doctor` 检查构建环境。

- main.go、panes.go、editor.go：本地库、导航、三栏 / 双栏 / 单栏和富文本编辑。结构化 JSON 为正文源，纯文本用于检索，Markdown 用于导出。
- internal/book、internal/syncer、sync.go、backup.go：[同步协议与恢复](SYNC.md)。版本向量处理并发修改，目录与网络仅负责传输。
- native.go、reminders.go、recurrence.go、reminder_page.go：[提醒与搜索](NATIVE.md)。settings.go、preferences.go：分组设置与更新界面。selection.go、internal/book/batch.go：列表选择与批量操作。window.go：登录启动、关窗、托盘恢复及退出确认。
- updates.go、internal/update：NSGo direct 渠道，只在请求时查找 GitHub Latest 的 nsgo-update.yaml。以 nsgo.yaml 内置的 Ed25519 公钥验证清单，由平台选择安装格式，按大小和 SHA-256 验证文件。网络层逐跳限制 HTTPS 主机，检查 15 秒，下载 5 分钟，包上限 64 MiB。下载及安装前各检查一次保存、同步、设置草稿和系统任务。失败不降级到未签名的旧协议。

## 维护翻译

1. `language.go` 的 `languages` 定义 BCP 47 标识、自称、日期格式。第一项简体中文为默认语言。界面通过 `a.tr("设置")` 或 `tr(cx, "设置")` 读取界面文案；不可对用户内容、协议字段或持久化标识做翻译。
2. 简体中文原文作为键。每个其他语言在 `translations/<语言标识>.json` 中提供同一组键，随应用离线嵌入。新增语言同时更新选择器测试、[语言对照](README.md#languages)及文档。格式参数须保留数量、顺序和类型，避免拼接句子。
3. 语言与外观保存成功后才更新窗口。用 `go test -run 'Catalogs|Language|Localized|Translations' .` 检查完整性、格式、草稿保留、失败回退和数据隔离。查看原生截图确认长文本、选择器、深色模式与小屏间距。
4. 左侧的示例笔记和文件夹是库中的数据，不是漏译。操作系统快捷操作在构建时写入，不能跟随会话动态切换。

## 测试

```sh
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
go install github.com/zricethezav/gitleaks/v8@v8.30.1
bash scripts/verify.sh
go tool nsgo test -target macos -run 'TestWorkspace|TestDesktopViews|TestSelectionViews|TestMacWindowRestore|TestDemoIsolation|TestCompact|TestLanguageViews|TestStorageViews' .
go tool nsgo test -target ios_simulator -device 'iPhone 18 Pro' -run TestCompact .
go tool nsgo test -target android -device '测试设备序列号' -run TestCompact .
```

桌面运行 `TestStorageViews` 生成各同步方式的示例截图。浏览器授权单测通过临时替身验证，不调用真实账号。安装 rclone 后用 `ALLNOTES_TEST_RCLONE=1 go test -count=1 -run TestRclonePractice ./internal/syncer`，在隔离目录和 alias 远端验证同步与备份，不使用个人配置。

`-run TestCompact` 包含列表、批量选择、备份与语言测试。原生截图输出到 `.nsgo/test/screenshots/<target>/`。GitHub Actions 的 Checks 会保存 Windows 和 Linux 的 JUnit 记录与截图。

使用临时库。macOS 原生窗口测试覆盖最小化、关窗和链接恢复；三端窗口事件、托盘丢失与退出确认另有模拟测试。登录启动和更新流程用测试替身验证开关、系统拒绝、启动方式、下载取消与校验失败。原生界面测试不能代替物理设备重启、通知或真实云端验收。不得自动修改开发机登录项。

## Windows / Linux 实体机验收

使用候选安装包、独立测试账户与临时数据，按 [桌面验收清单](DESKTOP-QA.md) 分别记录结果。设备上的原生测试可辅助定位问题，不能取代安装包实测。修改程序或重打包后必须核对摘要并复测。

## 发版检查

工作流：[Checks](../.github/workflows/ci.yml) 只有读取权限；[Publish verified release](../.github/workflows/publish.yml) 仅在维护者手动触发时获取发布权限。禁止将签名材料放入仓库或 Actions 中间产物。

1. 更新 nsgo.yaml、README、CHANGELOG 和官网资料。审阅所有公开文件、历史、标签、截图与忽略项，禁止提交私人工作流、账号、数据、签名材料和构建缓存。等同一提交的 [Checks](https://github.com/logdns/AllNotes/actions/workflows/ci.yml) 通过。
2. 在有 Xcode、Android SDK、JDK 17、OpenSSL、osslsigncode 的 Mac 上，将 apksigner 加入 PATH。设置 ALLNOTES_SIGNING_DIR 指向仓库外的受限目录。维护者使用加密的 windows.key、windows.crt、windows.pass 和独立 android.p12（别名 allnotes）、android.pass；目录 0700，文件 0600，离线加密备份。更新清单的独立 Ed25519 私钥为同目录下的 `updates.key`，仅在本机签署最终清单时传给 NSGo。必须加密备份；不要重新生成或覆盖，已有客户端只信任内置公钥。其他分发方需自行执行 `go tool nsgo keygen` 并配置自己的公钥、应用 ID 与仓库。普通开发无需发行密钥。
3. 正常发布使用 main 上成功的 Checks 推送运行。Windows、Linux 的 UI 报告和截图保存在 ui-windows、ui-linux。Ubuntu 构建 Windows、Linux、Android 中间产物，**signing-inputs 不可直接分发**。在对应提交的干净工作树执行 `bash scripts/sign-actions.sh <Checks运行ID>`，校验运行来源与归档摘要，在同一提交上用本机 Xcode 构建 macOS 和 iOS 模拟器包，给 Windows 主程序和新封装的安装程序签名，替换 Android 临时签名，核对证书。签名材料始终留在本机。`bash scripts/package.sh` 仍可用于独立本地验证，不用于 Actions 发布。`scripts/sign-updates.sh` 从便携 ZIP 提取已签名的独立 Windows EXE，以最终文件生成签名清单，固定版本 URL，执行四平台 preflight。仅上传 upload/ 的八个用户包、独立 EXE、nsgo-update.yaml、BUILD.txt 与 SHA256SUMS。为兼容旧客户端，清单摘要写入 BUILD.txt，再由 SHA256SUMS 覆盖。核对提交、平台、证书指纹、第三方声明与 ZIP 内容。保留文件名格式 `allnotes-X.Y.Z-平台-架构…`，不可向 SHA256SUMS 混入其他无关文件。
4. 为已验证的 SHA 创建 GitHub Release 草稿（target_commitish 为完整 SHA），上传并核对附件。创建并推送指向该 SHA 的带注释 vX.Y.Z 标签。手动触发 `publish.yml`，传入 `checks`（上述运行 ID）、`draft`（草稿 ID）和 `digest`（本地 SHA256SUMS 文件自身的 SHA-256）。工作流核对 main、标签、构建记录、版本顺序、便携 EXE 一致性、签名清单摘要及十二个附件后才发布为 Latest。测试版使用独立 Pre-release，不参与应用内更新。
5. 复核远端全部附件摘要与匿名下载。使用 `ALLNOTES_LIVE_VERSION=X.Y.Z go test -count=1 -run TestPublishedRelease ./internal/update` 以旧版协议从真实最新发布下载并校验 Windows 免安装包，不执行。另用上一版直发客户端和隔离测试库验证新清单及重启流程。再更新官网并检查安装、校验和回退链接。

发布后不要用同一标签替换二进制。如发现问题，暂停分发，说明影响，并通过新版本修复。[安装与回退](PACKAGES.md)
