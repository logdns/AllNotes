# 原生功能与平台边界

## 启动与窗口

桌面端「设置 → 通用 → 启动与窗口」修改当前用户的系统登录项，操作后重新读取实际结果。macOS 使用系统登录项或 LaunchAgent，Windows 使用用户启动项，Linux 使用 XDG 自启动。按钮被系统策略拒绝时请检查系统设置。无需让应用在开机前以管理员身份运行。

「自动启动时最小化」保存在本机 startup.json，仅在系统标记为登录启动时执行，不随笔记同步。可从 Dock 或任务栏恢复窗口；点击通知、系统快捷方式也会请求显示主窗口。手机端交给系统管理，不提供桌面启动选项。

「关闭窗口后继续运行」保存在本机 background.json，与开机启动无关：

| 动作 | macOS | Windows / Linux |
| --- | --- | --- |
| 最小化（⌘ / Ctrl + M） | 收到 Dock | 最小化到任务栏或由窗口管理器处理 |
| 关闭（⌘ / Ctrl + W） | 默认隐藏主窗口，从 Dock 恢复；关闭开关后退出 | 默认退出；开启后保留托盘图标，点击图标或选择「显示 AllNotes」恢复 |
| 退出（⌘ / Ctrl + Q） | 也可从应用菜单或 Dock 退出 | 也可从托盘菜单退出 |

最小化和隐藏都保留当前编辑位置，再次打开应用会请求恢复原窗口。Windows 通知区域或 Linux StatusNotifier 托盘不可用时，已开启后台运行的应用改为最小化；隐藏期间托盘消失也会恢复到任务栏。桌面环境可能限制激活或最小化。手动退出前若本机写入失败，会再试一次；仍失败或同步、更新未完成时可取消退出。注销或系统强制关闭不会等待用户确认。

## 用户能做什么

在编辑器点铃铛设置本机提醒。每条笔记在每台设备上最多一条规则，可随时修改或取消整组提醒。保存前核对「下次提醒」。

- 不重复：选日期和时间，或点 10 分钟后、1 小时后、明早 9 点。
- 每天、工作日（固定周一至周五，不判断法定节假日或调休）、周末（周六和周日）：选小时和分钟。
- 每周：至少选择一天，可多选。例如周一、周三和周五 09:00，若周一 09:00 已过，下次是周三。
- 每月：选 1–31 日或「最后一天」。缺少指定日期就跳过该月；最后一天按实际月长计算，含闰年。

首次保存才申请通知权限；拒绝后不伪造“设置成功”。新建或重新安排提醒时按当时的界面语言生成通知，不读取笔记内容；简体中文示例为「AllNotes / 有一条备忘录提醒，请打开查看。」点击后定位对应的未删除笔记。通知不是 Apple 提醒事项、Windows To Do 或日历事件。

应用内搜索使用平台输入框、搜索辅助角色和键盘搜索键。支持中文、多关键词交集、全半角、大小写、标题/正文/文件夹和标签。例如搜索「旅行 胶卷」同时命中文件夹和正文。默认不把笔记交给系统搜索。应用快捷操作只提供搜索和查看提醒两个固定入口，不列出最近笔记。

## 平台决策与官方依据

| 系统 | 计划通知 | 系统搜索及入口 | 尚需验收 |
|---|---|---|---|
| macOS | [UNUserNotificationCenter](https://developer.apple.com/documentation/usernotifications/scheduling-a-notification-locally-from-your-app)；必须是应用包，系统可在退出后投递 | Dock 快捷操作；可选 [Core Spotlight](https://developer.apple.com/documentation/corespotlight) 标题索引 | 实际通知权限、点击冷启动、正式签名后索引 |
| iOS / iPadOS | 同上；专注模式和通知设置可能影响展示 | 主屏幕长按快捷操作；支持时显示 Spotlight 开关。平板按窗口宽度切布局 | 物理设备锁屏、冷启动、时区切换和商店签名 |
| Windows | [ScheduledToastNotification](https://learn.microsoft.com/en-us/uwp/api/windows.ui.notifications.scheduledtoastnotification)，依赖应用标识和通知设置 | [Jump List](https://learn.microsoft.com/en-us/windows/win32/shell/taskbar-extensions) 启动应用内搜索；未注册 [Windows Search](https://learn.microsoft.com/en-us/windows/win32/search/windows-search) 内容提供程序 | 用安装包安装后测试账户、退出投递、任务栏入口 |
| Android | [AlarmManager](https://developer.android.com/develop/background-work/services/alarms/schedule) 非精确模式，Android 13+ 请求 POST_NOTIFICATIONS。未申请精确闹钟权限；强制停止或省电可能推迟投递 | [App Shortcuts](https://developer.android.com/develop/ui/views/launch/shortcuts)；未接 [AppSearch](https://developer.android.com/develop/ui/views/search/appsearch)，它是设备内结构化检索，不应等同所有启动器的全局搜索 | 真机重启、强制停止、OEM 电池管理、权限拒绝 |
| Linux | [freedesktop.Notifications](https://specifications.freedesktop.org/notification-spec/latest/) 通过 D-Bus 发送，调度在应用内；退出时不投递 | [.desktop Actions](https://specifications.freedesktop.org/desktop-entry/latest/extra-actions.html)；未注册 [GNOME SearchProvider2](https://developer.gnome.org/documentation/tutorials/search-provider.html) 或 KDE 插件 | GNOME / KDE、发行包安装、通知服务不可用 |

系统机制依据上述文档及 NSGo 0.8.0 的 [notifications](https://nsgo.dev/docs/notifications.md)、[services](https://nsgo.dev/docs/services.md) 与平台后端核对。**机制支持不代表已在该平台真机验证。**

## 实现与隐私边界

- 计划记录仅存本机，使用独立的 reminders.json。日期选择器的 UTC 字段代表日历上的数字，转换为设备本地时间，拒绝已过去或夏令时跳过的时刻。保存为带偏移的时间点；在其他时区打开显示对应本地时间。夏令时回拨的重复时刻沿用 Go 的默认选择。以后可加显式偏移选择。
- 重复规则按本地墙上时钟计算，下次预览跳过不存在的时刻，不按 24 小时累加。每天、每周使用系统重复调度，实际夏令时处理由平台决定；每个勾选的星期占一个通知名额。Windows 退出前排好的下一次可投递，后续续排依赖进程运行或重新打开。Linux 需要保持运行。
- 每月按真实日历预排接下来 6 次独立通知，运行时到期续排，启动时重新计算。请在这 6 次用尽前重新打开应用。系统配额不足时可能无法安排所有通知。跨时区后请完全退出再打开以重新安排，之前已预排的单次通知按原时间点投递。
- 启动时不主动申请权限，已有权限才重排未来提醒；已过期的单次提醒保留在「已到期」，重复提醒显示下一次，不补发。系统接受请求不等于保证送达，尤其是超出系统限额、被静音或撤销权限时。被删除的笔记撤销计划，恢复笔记不恢复提醒。
- NSGo 的系统通知和静态快捷操作分别经 OnNotificationPress / OnOpenLinks 分派。仅处理已知动作与匹配当前库的标识；不解析任意路径、不联网。旧版示例笔记 ID 可能包含标题，系统侧改用不含明文的固定长度标识。
- Spotlight 开关单独即时保存。初次启用重建，更新使用 600 ms 防抖和串行后台任务；移除已删除笔记和空标题，关闭后清除本应用的系统索引。清理失败会显示状态并保留重试标记。关闭不会清空系统自己保存的截屏或历史。
- Spotlight 可能让标题出现在系统建议中。开启演示不会清空既有系统结果，但在演示中拒绝打开真实笔记，不调度示例提醒。敏感演示前关闭 Spotlight 并确认清除结果。
- 没有用导出明文文件到用户文档目录的方式模拟 Windows / Linux 搜索。后续若需要系统内容索引，应由用户分别授权，可清除、有生命周期测试，并处理多用户和卸载残留。

## 验收路径

1. 用新临时库和拒绝权限分别运行；确认未主动弹窗、拒绝不写入计划。再授权，创建、改期、退出、等通知、点击返回、删除、恢复。Linux 分开记录运行中与退出后结果。
   - 每周多选三个星期，改为周末，再改为每月 31 日和月末。检查跨二月、夏令时、跨时区重启、点击回到原笔记；删除后不再有该笔记的计划，恢复不重建。确认通知没有标题或正文。
2. 搜索中文、组合字符、全角英文、跨字段词，确认最近删除与演示库不混入。检查桌面右键与手机长按的两条快捷操作。
3. Apple 测试库明确开启索引，核对标题、重命名、删除、冷启动、关闭清除。测试结束删除测试索引。不要使用真实笔记截图。
4. 自动化覆盖见 native_test.go 和 main_test.go。前者使用测试替身，不写入真实 Spotlight 或请求真实通知授权；后者与 selection_test.go 验证界面。Windows 与 Linux 的 CI 分别在托管 Windows 桌面和 Xvfb + Openbox 中运行，不能证明真实通知投递、登录启动或托盘集成。
