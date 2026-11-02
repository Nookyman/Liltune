# netease — 网易云音乐终端 Agent

一个基于 Go 的网易云音乐终端播放器。它通过 **chromedp 自动化网易云官方网页**，由网页负责音频播放，终端负责交互与状态展示。**不自行实现音频解码、不下载/转发/上传歌曲、不爬虫、不绕过版权或 DRM**。

- **Go 内核**：命令调度、状态管理、浏览器自动化
- **Bubble Tea TUI**：交互式终端界面 + 歌词滚动显示
- **Python SDK**：通过本地 HTTP API 调用同一个 Go 内核

## 特性

- 二维码 / 账号密码登录
- 搜索歌曲（编号 / 歌名 / 歌手 / 专辑）
- 播放 / 暂停 / 恢复 / 停止 / 下一首 / 上一首
- 播放模式：顺序、随机、列表循环、单曲循环
- 歌单：查看队列、添加到「我喜欢的音乐」
- 歌词显示（含 LRC 时间轴解析与滚动）
- 状态实时同步（读取网页真实播放状态，不伪造）

## 架构

```
Terminal TUI ─┐
              ├─> Go Core Engine ─> Web Controller ─> Browser Manager ─> chromedp/CDP ─> Chrome ─> 网易云网页
Python SDK ───┘
```

终端和 Python SDK 共享同一个 Go 内核、同一个浏览器实例和同一个播放状态。

## 环境要求

- Linux（优先 Ubuntu / Linux Mint；开发环境 WSL2 Ubuntu）
- Go 1.22+
- Google Chrome（Ubuntu 24.04 的 Chromium 是 snap 版，在 WSL2 下不可靠，推荐 Chrome 官方 .deb）

### 安装 Go（用户目录，免 sudo）

```bash
bash scripts/install-go.sh
```

### 安装 Chrome（需 sudo）

```bash
bash scripts/install-chrome.sh
```

## 构建

```bash
make build          # 生成 bin/netease（本机）
make build-all      # 交叉编译 linux/darwin/windows 多平台二进制
make install        # 安装到 ~/.local/bin/netease
```

## 使用

```bash
./bin/netease            # 交互式 TUI
./bin/netease --api-only # 仅启动 HTTP API（供 Python SDK 调用）
./bin/netease --headless # 强制无界面浏览器
```

交互命令（输入 `/` 前缀）：

```text
/login [账号 密码]   登录（默认二维码，或账号+密码）
/search 晴天         搜索歌曲
/play 1              播放第 1 个搜索结果
/pause | /resume | /stop
/next | /previous
/mode shuffle        顺序 sequential | 随机 shuffle | 列表循环 loop | 单曲循环 loopone
/add 2               第 2 首加入「我喜欢的音乐」
/playlist            查看当前队列
/lyric               显示歌词
/status              播放状态
/help                帮助
/quit                退出
```

快捷键：`空格`=播放/暂停，`n`=下一首，`p`=上一首，`l`=歌词，`Ctrl+C`=退出。

## 配置

复制 `config.yaml.example` 到 `~/.config/netease/config.yaml` 后按需修改。浏览器类型 `auto` 会自动检测 Chrome/Chromium/Edge，也可用 `executable_path` 手动指定。

## Python SDK

```bash
cd sdk/python && pip install -e .
```

```python
from netease import MusicClient

client = MusicClient()       # 默认 127.0.0.1:8899
client.search("晴天")
client.play(1)
client.pause()
client.next()
```

详见 [sdk/python/README.md](sdk/python/README.md)。

## 开发说明

- 网页 CSS 选择器集中在 `internal/web/selectors.go`，网易云前端偶有变动时先改这里。
- 所有播放状态来自网页真实 DOM / `<audio>` 元素反馈，命令成功与否以网页实际反馈为准。
- 分阶段开发（见 `技术路线.md`）；选择器与音频输出需在安装了 Chrome 的 Linux 桌面环境做 Phase 0 验证。
