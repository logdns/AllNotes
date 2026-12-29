# AllNotes · 预览审计记录

## v0.2.1 公开版增量

- 签名变更：Windows 使用项目自签名证书，主程序和向导分别核验；免安装 ZIP 仅放已签名主程序与第三方声明，解压后逐字节比对。Android 改用独立项目证书，不能直接覆盖旧调试包。macOS 仍是 ad hoc。
- 增加 TestDesktopViews，覆盖阅读、外观、搜索和设置入口；新增 5 张测试库截图。两个外部链接仅在主动点击后打开，使用固定 HTTPS 地址，不传笔记或参数。
- v0.2.1 标签构建：[Checks](https://github.com/logdns/AllNotes/actions/runs/52459511180) 通过；19 个顶层测试，竞态检测通过，语句覆盖率 71.9%。macOS 4 项界面测试通过。发布的 8 个包与两个说明、校验文件均已逐一比对远端摘要。本次未重新执行 iOS 与 Android 模拟器测试，手机界面验证记录见下方 v0.2.0 基线。
- [公开内容检查](PUBLICATION.md) · [版本和证书核对](PACKAGES.md)。未新增 Windows/Linux 实机或手机物理设备验收。下方覆盖率、模拟器与签名结论仅对应旧版。

## v0.2.0 历史基线

范围：应用代码、锁定依赖、系统能力、测试数据、构建配置与发布资产。以下是本轮开发自查，不是第三方安全认证、渗透测试或全平台真机验收。

## 发现与处理

| 发现 | 已采取的措施 | 回归证据 |
|---|---|---|
| 旧同步表单只检查 HTTPS 前缀；请求阶段虽会拒绝 URL 内凭据，但配置可能先写入磁盘 | 保存前与请求阶段共用 ValidEndpoint，拒绝 URL 内账号、查询及片段。密码交系统凭据存储，不明文回退 | TestRejectCredentialsInEndpoint、TestManualCredentialsAreNotInFiles |
| S3 非正常响应可能反复返回同一 continuation token | 对空或与前一页相同的令牌报错，外层仍有截止时间 | 双页正常路径 TestWebDAVAndS3；异常返回另需集成验证 |
| 示例笔记 ID 包含明文标题，直接传入系统会扩大信息暴露 | 系统使用固定长度标识；通知中不放标题与正文；Spotlight 明示授权，仅索引标题 | TestReminderLifecycle、TestDeviceSearch |
| 云端写入不能等同本机授权 | 提醒、索引标记、设备标识及凭据与云快照分离；删除后取消本机计划；演示库不打开真实笔记 | TestDenied、TestRestorePendingOnly、TestDemoIsolation |
| 日历值与实际时刻混用可能造成跨时区偏移 | 用本地年月日时分重新构造时间点，拒绝夏令时跳过的时刻 | TestPickerTime |
| 工作树含缓存、构建产物及潜在个人配置 | 忽略本机库、签名材料与构建目录；CI 只读权限、固定 Action 提交；按本轮构建路径与白名单收集包 | scripts/verify.sh、scripts/package-preview.sh |

## 检查与证据

- Go 1.27.5，NSGo v0.8.0。18 个顶层测试，含模拟 HTTPS WebDAV、S3、双端目录、断网冲突、损坏库、拒绝权限与索引开关。macOS 本机 go test -race -count=1 -coverprofile=coverage.out ./... 通过，语句覆盖率 71.3%。覆盖率不是安全保证。
- 本轮 go mod verify、go mod tidy -diff、go vet、actionlint、五目标 nsgo check 均通过。govulncheck v1.11.0 本机默认目标未报告可调用的已知漏洞；Gitleaks v8.30.1 历史扫描未发现命中。并未检查所有外部 CLI、Apple/Android 系统库或全部未知缺陷。
- macOS：3 个原生窗口测试。iPhone 18 Pro / iOS 27 模拟器、Pixel 8 / Android 15 API 35 ARM64 模拟器：各 1 个紧凑布局流程，均检查了列表、编辑器、预设提醒与设置。Android 额外安装测试 APK、冷启动并分派两条快捷动作，核对了提醒页和搜索键盘。未使用真实用户库。
- 通知与 Spotlight 的授权、投递、跳转、清除主要用 NSGo 测试替身；模拟器截图不能证明实际后台送达。Windows 与 Linux 交叉构建，GitHub Linux CI 以无头方式测试，不等于桌面实测。
- 预览构建检查了 iOS Info.plist、Android res/xml/shortcuts.xml、Linux .desktop 的搜索与提醒入口。APK 目标 SDK 36，ARM64，apksigner v2 验证通过。应用请求 INTERNET、POST_NOTIFICATIONS；最终清单另含运行时网络状态、Wi-Fi 多播状态、振动、接收开机广播权限。无精确闹钟权限。正式版应复核运行时默认权限并按实际需要裁剪。
- 复验方法见 [发布手册](RELEASE.md)。GitHub 上核对 [Checks](https://github.com/logdns/AllNotes/actions/workflows/ci.yml) 的 commit，下载包核对 BUILD.txt、SHA256SUMS。

## 未消除的风险

1. 笔记和同步快照为明文，服务器和目录需信任，未知来源文件不可直接导入。服务端版本历史、旧设备缓存和系统搜索历史不会因本地删除而保证擦除。
2. 同步以完整快照为单位，无端到端加密、服务端真实性证明或恶意写入隔离。已有 64 MiB 单快照上限，不适合大库或多人共写。保存频繁重写文件，超大文档时需再做性能评估。
3. 未授权真实云账号，未测供应商限流和真机后台电源策略。对退出状态、再次开机、权限撤销、跨时区重复时刻等仍需逐厂商验证。
4. 仅限开发预览，macOS 临时签名未公证、Android 调试签名、Windows 未做可信发行签名、iOS 仅模拟器。请勿作为生产环境唯一数据副本。
