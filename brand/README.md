# AllNotes 品牌素材

![AllNotes](AllNotes-Wordmark.svg)

标识由一叠向左错开的便签和一个大写 A 组成。向上扬的横画像一笔划过的荧光笔，底部短线代表一行文字。配色取自便签纸，编辑区留给内容。

- [AllNotes.icon](AllNotes.icon/) 是可在 Apple Icon Composer 打开的源工程。图层从前到后是 Ink（字母与笔触）、Paper（纸面）、Sun（背纸），1024 × 1024 SVG，无预裁外轮廓。深色版将纸面改为炭灰，A 使用亮金。
- [AllNotes.png](AllNotes.png) / [AllNotes-Dark.png](AllNotes-Dark.png) 是 Icon Composer 的 Default / Dark 导出。非 Apple 平台的构建使用通用 PNG，Apple 平台读取原工程。small.png 用于侧栏。
- [Mark.svg](Mark.svg) 是扁平矢量标识；[浅底组合](AllNotes-Wordmark.svg) / [深底组合](AllNotes-Wordmark-Dark.svg) 为独立路径字标，不依赖字体。组合标建议宽度不小于 144 px，四周至少留一个字母笔画两倍的空白。
- 界面使用系统字体。浅色正文字色 #202024，纸面 #FFFFFF，侧栏 #F4F4F6，笔记选中底色 #FFE69B。金色用于图标或底色，不作为小号正文色。

修改后在 macOS 上运行：

```sh
open -a "Icon Composer" brand/AllNotes.icon
sh brand/export.sh
```

脚本调用独立安装的 Icon Composer 自带的 ictool 和系统 sips。若改动图形结构，需同步更新扁平 SVG 与字标。示例中的京都插画位于 [assets/kyoto.jpg](../assets/kyoto.jpg)，随应用离线提供。
