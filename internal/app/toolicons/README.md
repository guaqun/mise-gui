# mise GUI 工具图标包（64x64 PNG）

49 个常用 mise 工具的官方彩色图标，统一 64x64 透明底 PNG，总计约 200KB。
来源：Devicon（MIT，彩色 original 版）为主，uv/bat/aws-cli/gcloud/azure-cli 来自
Simple Icons（CC0，单色+品牌色）。图标本身是各品牌商标，仅用于指代对应工具；
仓库里保留本说明即满足 Devicon 的 MIT 声明要求。

## 接入方式（给哈基米）

1. 把 icons/ 整个目录放进仓库 `internal/app/toolicons/`，用 go:embed 打包：
   `//go:embed toolicons/*.png` + embed.FS，按工具名查 `<tool>.png`，
   别名映射见 manifest.json（nodejs->node.png、golang->go.png、cargo->rust.png、
   kubernetes->kubectl.png）。启动时或首次用时 ui.DecodeBitmap 解码并缓存
   map[string]*ui.Bitmap，不要每帧解码。
2. toolBadge 改为：有图标 -> 32x32 圆角底砖（浅色 #f3f4f6 / 深色 #26262a 一类
   中性底，LightDark）+ ui.Image 图标 22x22 居中；底砖必须有，ansible/deno/gh/rust
   是黑色图标，深色模式下无底砖看不见。无图标 -> 保留现有字母徽标兜底。
   图标源图 64px 显示 22pt，Retina 下依然锐利。
3. 工具名先规范化再查：取冒号/斜杠前段（npm:xxx、github:owner/repo 这类
   backend 全名取最后一段或直接兜底字母），小写，去掉 @版本。
4. 不要运行时联网下载图标（离线/代理问题），全部 embed；新增工具图标走
   同流程补图进仓库。
