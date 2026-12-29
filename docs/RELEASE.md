# 从需求到发布

## 1. 定义验收范围

开分支前确认现有工作树、目标平台、上次版本、数据迁移与回滚方案。每个需求记录入口、正常路径、拒绝授权或离线时的表现、验收证据、未覆盖设备。测试库一律放临时目录。跨平台变更先查[原生能力矩阵](NATIVE.md)，涉及同步先查[同步协议](SYNC.md)。

## 2. 实现和审查

1. 更新领域模型和测试，再接 UI 及平台适配。跨设备数据不隐式启用系统能力。
2. 运行 `go mod tidy` 并审阅依赖差异。避免在修复中混入无关更新。
3. 运行 `go tool nsgo doctor`。本项目 CLI 在 go.mod 固定；不要用另一套全局版本打包。
4. 对示例库检查三栏、窄屏和手机界面，重点看键盘、工具栏溢出、权限提示和无障碍。不要提交真实笔记截图。
5. 更新 nsgo.yaml 的版本、README、CHANGELOG 和相关文档。保留分层品牌源。检查 `git diff --check`、暂存差异、忽略规则和签名文件。

## 3. 本地与 CI

在已有 Go 环境中安装锁定版本的扫描器；按组织策略使用可信软件源：

~~~sh
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
go install github.com/zricethezav/gitleaks/v8@v8.30.1
bash scripts/verify.sh
actionlint
~~~

脚本依次核对模块、格式、vet、竞态与覆盖率、已知漏洞和 Git 历史中的潜在密钥。只有已经提交的变更才会进入 Git 历史扫描，另需审阅未跟踪文件。GitHub Actions 在 main 推送与 PR 运行，使用只读权限、固定版本 Actions、Ubuntu 干净环境和原生 Linux 编译，不携带签名私钥。

~~~sh
go tool nsgo test -target macos -run 'TestWorkspace|TestDesktopViews|TestDemoIsolation|TestCompact' .
go tool nsgo test -target ios_simulator -device 'iPhone 18 Pro' -run TestCompact .
go tool nsgo test -target android -device '测试设备序列号' -run TestCompact .
~~~

先启动专用模拟器并替换设备名。不要把真实权限弹窗自动化成“允许”。检查 .nsgo/test/screenshots 下的测试图，再复制需要的截图到 docs/screenshots。

## 4. 五端构建

在安装 Go、Xcode、Android SDK、JDK 17、OpenSSL 和 osslsigncode 的 Mac 上，将 Android SDK build-tools（含 apksigner）加入 PATH。从干净的已审阅提交运行。若只需要普通本地构建，用 `go tool nsgo build -target native -open=false`，不需要发布密钥。

签名脚本只给维护者使用。设置 ALLNOTES_SIGNING_DIR 为仓库外的受限目录，默认 ~/.config/allnotes-signing。Windows 需要带 codeSigning 用途的自签证书 windows.crt、加密 PEM 私钥 windows.key 和单行口令 windows.pass；Android 需要独立 PKCS#12 android.p12（别名 allnotes）和 android.pass。文件权限 0600，目录 0700。不要启用 shell 跟踪。备份到加密的离线介质，密钥与口令分开保管。自建包使用自己的身份与指纹，不要冒用上游。

~~~sh
bash scripts/package-preview.sh
~~~

脚本执行五目标静态检查、全新目录打包、macOS 临时签名验证、Windows 应用与安装向导自签名验证、免安装 ZIP 解压比对、Android APK 签名及各安装包校验。输出 `dist/preview-<version>-<随机串>/upload/`。只上传这个目录中的 8 个包、BUILD.txt、SHA256SUMS；不要上传整个 dist、调试缓存或自动生成的网络安装脚本。核查 BUILD.txt 的 commit 是本次 HEAD，不混用先前目录。版本号从 nsgo.yaml 读取。脚本**不推送、不发布**。

额外验收：Android SDK 的 apksigner verify 和 aapt dump permissions；iOS 的 Info.plist、Linux 的 .desktop；正式发布需另走真实签名、公证、真机、商店隐私声明和更新兼容性检查。本脚本只适用于开发预览。

## 5. 授权发布

确认仓库、权限、版本、可见性和渠道，检查远端 main 与已审阅 SHA 相同、Checks 成功且没有同名标签。以 v0.2.1 为例，后续修改版本和发布说明：

~~~sh
gh repo view logdns/AllNotes --json visibility,viewerPermission
gh run list --commit "$(git rev-parse HEAD)"
git tag -a v0.2.1 -m 'AllNotes v0.2.1 preview'
git push origin refs/tags/v0.2.1
# UPLOAD 指向本次脚本打印的 upload 目录
gh release create v0.2.1 "$UPLOAD"/* --repo logdns/AllNotes --verify-tag \
  --prerelease --title 'AllNotes 0.2.1 · 开发预览' --notes-file docs/releases/v0.2.1.md
gh release view v0.2.1 --repo logdns/AllNotes --json url,tagName,isDraft,isPrerelease,assets
~~~

核对远端每个附件的字节数和 SHA-256 摘要；如果 API 没有摘要，重新下载到临时目录再校验。GitHub 自动附加的 Source code 压缩包不属于自建的 8 个包。

## 6. 安装、校验与回退

下载系统对应的文件和 SHA256SUMS，在同一目录执行 `shasum -a 256 文件名` 或 PowerShell 的 `Get-FileHash 文件名 -Algorithm SHA256`，与清单中的对应行比较。下载齐全部附件可用 `shasum -a 256 -c SHA256SUMS`。校验和只能检查一致性，不替代发行签名。iOS 模拟器 ZIP 解压后用 `xcrun simctl install booted AllNotes.app`；不能装到真机。

升级前退出程序，备份设置中显示的本机目录。需要回退时先停止同步，保留当前副本，使用已验证的旧程序和兼容备份在隔离环境打开。不要回写旧快照覆盖云端，不要移动已发布标签。出现数据风险先暂停分发并说明影响，发布新修订修复。

## 7. 公开验收

按[公开边界](PUBLICATION.md)复核仓库与附件，按[下载指南](PACKAGES.md)用未登录会话测试。同步更新独立下载页的固定版本及摘要链接。
