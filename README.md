<div align="center">
  <img src="resources/icon.png" width="128" alt="mise GUI icon">
  <h1>mise GUI</h1>
  <p>简体中文 | <a href="README.en.md">English</a></p>
</div>

基于 [MyGo](https://github.com/egoist/mygo)（`mygo/ui` Native UI）构建的纯 Go 桌面端 [mise](https://mise.en.dev) 管理工具。无需 WebView 与前端构建链，零 cgo（`CGO_ENABLED=0`），原生 GPU 渲染，启动快、内存占用低。

> 非官方项目，与 mise / MyGo 官方无关。所有操作最终都通过调用本机 `mise` CLI 完成，GUI 不直接改写 mise 的数据文件。

## 下载安装（macOS arm64）

推荐用 Homebrew 安装（自有 tap）：

```bash
brew install --cask guaqun/tap/mise-gui
```

或到 [Releases](https://github.com/guaqun/mise-gui/releases) 下载最新版
`mise-gui-*-arm64.dmg`，打开后把 `mise GUI.app` 拖入「应用程序」。

本应用未做 Apple 签名公证，从浏览器下载会带隔离标记，首次打开可能提示
「已损坏」或无法验证开发者。拖入「应用程序」后在终端执行一次：

```bash
sudo xattr -dr com.apple.quarantine "/Applications/mise GUI.app"
```

然后正常打开即可。前提：本机已安装 [mise](https://mise.en.dev)
（`brew install mise` 或官方脚本），且在 `PATH` 或常见路径中。

Windows / Linux 暂未提供预编译包，尚未实机测试，请自行从源码构建测试。

## 截图

以下界面使用示例工作区数据渲染。

![工具与版本](docs/screenshots/tools.png)

![Python 环境](docs/screenshots/python.png)

![配置 mise.toml](docs/screenshots/config.png)

![环境变量](docs/screenshots/env.png)

![健康检查](docs/screenshots/doctor.png)

![设置](docs/screenshots/settings.png)

## 平台支持状态

| 平台 | 状态 |
|---|---|
| macOS (arm64) | ✅ 日常使用，实机验证 |
| Windows | ⚠️ 代码已做路径/配置目录兼容（代理跟随系统模式等价于继承环境变量），**尚未实机测试，请自行测试**；遇到问题欢迎提 Issue 并附日志 |
| Linux | ⚠️ 同上（代理跟随系统模式等价于继承环境变量），未实机测试 |

## 核心功能

- **工具与版本管理** 支持按名称排序、搜索版本，以及按已激活、可更新或缺失筛选。点击工具名展开详情，可复制安装路径、切换项目或全局版本。安装前可预览命令和作用范围。批量升级和卸载仅针对当前结果中的选中项，筛选隐藏的工具会自动取消选择。
- **项目目录与 mise.toml 配置**：目录选择器/最近目录下拉/从 Finder 拖拽切换工作目录；配置文件列表（区分全局与项目级）；内置 TOML 编辑器，语法高亮、未保存提示、外部修改冲突检测、软链安全原子保存、`Cmd+S` 保存刷新。
- **环境变量** 按与系统环境的差异分组，支持搜索、按来源筛选和复制值。长 PATH 默认显示前三项，搜索命中时自动展开。离开页面后会重新隐藏敏感值。
- **健康检查（mise doctor）**：版本、Shell 激活与 Shims 状态、核心目录复制、警告分组折叠、未信任配置一键 trust、完整报告复制。
- **Python 环境（uv / .venv）**：与 mise 清晰分工（mise 管 Python/uv 版本，uv 管项目 `.venv` 与依赖，强制 `--no-managed-python --no-python-downloads`，绝不下载独立 Python 或向系统 Python 装包）：
  - **当前工作区详情**：自动识别 `uv` / `pyproject` / `requirements` / `仅 .venv` 项目类型，检查 `.venv` 健康状态（失效解释器红字标出 + 重建）、依赖冲突（`uv pip check`）、`uv.lock` 过期检测、包列表搜索（可编辑包标「本地」）、懒计算 `.venv` 占用大小、一键同步/重建/安全删除 `.venv`（符号链接不跟随）、以及 `mise` 项目级 `python.uv_venv_auto`（`--local`）一键开启。
  - **项目扫描总览**：支持自定义扫描根目录，增量扫描所有 Python 项目（深度上限 4、跳过 `.git`/`node_modules`/`.venv` 内部与软链目录、上限 500 项、可取消），按「已失效 > 无环境 > 健康」排序，点击即切换查看详情。
- **设置**：
  - mise 本体版本管理：当前版本/安装方式（Homebrew / 官方脚本）识别、检查更新、按安装方式升级（`brew upgrade mise` / `mise self-update`）。
  - **网络代理**：支持「跟随系统（macOS 实时读取 `scutil --proxy`）/ 手动（HTTP/HTTPS/SOCKS5 + NO_PROXY，密码自动脱敏且 `state.json` 权限 `0600`）/ 不使用代理（强制剥离环境变量直连）」，同时作用于 `mise` 与 `uv` 子进程，支持一键测试连接。
  - Go 工具安装位置（GOBIN 策略）：独立目录 `~/go/bin`（推荐，升级 Go 不重装工具）/ 随 Go 版本，二选一并给出推荐；已有工具迁移检测，已存在默认跳过、覆盖单独确认。
  - 主题：跟随系统 / 浅色 / 深色。
- **效率**：`Cmd+K` 命令面板（支持拼音关键词）、`Cmd+1..5` / `Cmd+,` 切页、长命令流式输出+可取消+已用时长+完成系统通知、单实例（重复启动/点击通知只聚焦已有窗口）、窗口大小位置与上次页面记忆、命令日志。

## 环境要求

- **Go** `1.27.4+`（源码构建时）
- **mise** 已安装并在 `PATH` 或常见路径（`/opt/homebrew/bin/mise`、`~/.local/bin/mise`）中
- （可选）MyGo CLI，热重载开发与打包：
  ```bash
  go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13
  ```

## 运行与打包

```bash
go run .          # 直接运行
mygo dev          # 热重载开发
mygo build        # 打包原生安装包（macOS .app/.dmg 等），产物在 build/
```

仅编译单个可执行文件（Release 精简版）：

```bash
CGO_ENABLED=0 go build -trimpath -tags mygo_noinspector \
  -ldflags "-s -w -X github.com/egoist/mygo.production=1" \
  -o ./build/mise-gui .
```

## 快捷键

| 快捷键 | 功能 |
|---|---|
| `Cmd + K` | 命令面板 |
| `Cmd + 1..5` | 切换 工具 / 配置 / 环境 / 健康检查 / Python 环境 |
| `Cmd + ,` | 打开设置 |
| `Cmd + F` | 聚焦搜索框 |
| `Cmd + R` | 刷新当前目录 |
| `Cmd + S` | 配置页保存 |
| `Alt + Cmd + I` / `F12` | 内置 UI Inspector（开发构建） |

Windows/Linux 下 `Cmd` 对应 `Ctrl`（未实机验证）。

## 开发与测试

```bash
go test ./...
go vet ./...
```

项目使用 MyGo `ui.NewTester` 做无窗口 UI 交互测试。排查 mise 命令问题可点右上角「日志」筛选失败记录、复制命令输出，或 `MISE_VERBOSE=1 go run .`。

## 项目结构

```text
miseGUI/
├── main.go                 # 入口、单实例、通知点击、窗口复用
├── mygo.json               # MyGo 打包配置
├── resources/icon.png      # 应用图标
└── internal/
    ├── mise/               # mise CLI 封装层
    │   ├── client.go       # 命令执行、PATH/shims 解析、流式输出
    │   ├── tools.go        # ls/outdated/install/use/upgrade/uninstall
    │   ├── config.go       # 配置读写、原子保存、软链处理
    │   ├── env.go          # env 解析
    │   ├── doctor.go       # doctor 结构化解析与警告分组
    │   ├── settings.go     # go.set_gobin、Go 工具迁移扫描
    │   └── self_update.go  # mise 本体版本检查与升级
    └── app/                # MyGo Native UI 层
        ├── app.go          # 主布局、侧边栏、命令面板
        ├── state.go        # Signal 状态与异步任务调度
        ├── persist.go      # 工作目录/最近目录/窗口几何/主题持久化
        ├── styles.go       # 样式与明暗配色
        ├── tools_view.go   # 工具与版本页
        ├── config_view.go  # 配置编辑页
        ├── env_view.go     # 环境变量页
        ├── doctor_view.go  # 健康检查页
        └── settings_view.go# 设置页
```

## License

MIT
