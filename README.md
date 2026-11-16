# netease — 网易云音乐终端播放器

一个 Go 写的终端网易云播放器：搜索、播放、歌词、扫码登录，跑在 Linux / macOS / Windows 上。
支持两种工作模式，**下完就能用**，不需要折腾环境：

- **browser 模式**：内置 chromedp，自动驱动你机器上已装的 Chrome / Chromium / Edge / Brave 打开网易云网页播放。
- **api 模式**：从 NetEaseCloudMusicApi 服务取数据，用本机的 mpv / ffplay 出声 —— **完全不需要浏览器**（只装了 Firefox 也能用），并且先把音轨缓存到本地再播，进度与音频时钟 1:1。

默认是 `auto`：有 Chromium 系浏览器就用 browser 模式（开箱即用），没有但装了 mpv/ffplay 且本地有 API 服务就用 api 模式。

> 本程序不实现音频解码、不代理/上传歌曲、不绕过版权或 DRM（api 模式的「解灰」由 API 服务自行提供，默认关闭）。

## 快速开始

1. 下载对应平台的压缩包（`netease-linux-amd64.tar.gz` / `netease-darwin-arm64.tar.gz` / `netease-windows-amd64.zip` …）并解压。
2. 直接运行：
   ```bash
   ./netease                # Linux / macOS
   netease.exe              # Windows（双击或在终端里运行）
   ```
3. 在 TUI 里输入 `/login` 登录（下面四种方式任选），然后直接输入歌名回车播放。

首次运行不需要任何配置文件：程序会把配置、缓存、登录态放到各平台的标准目录（见下表），并在启动时打印本次选中的模式与实际使用的播放器/浏览器。

首次运行的系统提示（未签名的开源二进制，属正常现象）：

- macOS：`xattr -d com.apple.quarantine ./netease`（或在「系统设置 → 隐私与安全性」里允许）
- Windows：SmartScreen 提示时点「更多信息 → 仍要运行」

## 登录方式（四选一）

| 命令 | 说明 | 适合 |
|---|---|---|
| `/login` | 终端二维码。**网易云 App 或微信**都能扫：二维码里带 `chainId`，微信扫会在微信内置浏览器里打开登录页，登录完终端自动继续 | 手机在手边 |
| `/login password` | 弹窗输入账号（手机号/邮箱）+ 明文密码，**密码不回显、不进 shell 历史** | VS Code / 远程终端里打字 |
| `/login password <账号> <密码>` | 一条命令直接登录，便于脚本（但密码会留在历史里） | 自动化 |
| `/login browser` | 打开一个真实浏览器窗口，在里面用手机号/密码/微信/扫码随便哪种方式登录，登录成功后终端自动导入会话 | 想用浏览器登录、或在电脑上用微信 |
| `/login cookie MUSIC_U=...` | 粘贴浏览器 DevTools 里 music.163.com 的 `MUSIC_U` | 已有现成 cookie |

扫码后终端会自动等待并在登录成功时清掉二维码；二维码 2 分钟过期，过期后重新 `/login` 即可（每次都会申请一个全新的 key）。
登录态保存在各平台的数据目录里，重启后保持。

## 运行模式怎么选

```bash
netease                  # auto：按本机条件自动选（推荐）
netease --mode api       # 强制 api 模式（需要 API 服务 + mpv/ffplay）
netease --mode browser   # 强制 browser 模式（需要 Chromium 系浏览器；http/web 是同义写法）
netease --api-only       # 只跑本地 HTTP API（127.0.0.1:8899），给脚本 / Python SDK 用
netease --version
```

| | browser 模式 | api 模式 |
|---|---|---|
| 需要 | Chrome / Chromium / Edge / Brave | NetEaseCloudMusicApi 服务 + mpv（或 ffplay） |
| 出声方式 | 浏览器网页播放器 | 本机播放器播本地缓存文件 |
| 依赖浏览器 | 是（必须是 Chromium 系，Firefox 不支持 CDP） | 否 |
| 音质/稳定性 | 取决于网页播放器 | 更高（可 `lossless`），进度与音频严格同步 |
| 适合 | 只是想听歌、机器上有 Chrome | 想更稳、更省资源、没有 Chrome |

两种模式的命令完全一致（`/search`、`/play`、`/lyric`、`/login` …），随时用 `--mode` 切换，不用改配置。

### api 模式的两步准备

```bash
# 1) 一个 NetEaseCloudMusicApi 服务（本机或局域网任意一台机器）
cd api-enhanced && pnpm i && PORT=3000 node app.js

# 2) 一个原生播放器
#    macOS:  brew install mpv
#    Linux:  sudo apt install mpv   （或 ffmpeg，自带 ffplay）
#    Windows: winget install mpv    （或 choco install ffmpeg）
```

服务不在本机时改 `backend.base_url`（例如 `http://192.168.1.10:3000`）。播放器路径不在 PATH 里就设 `backend.player_path`。

## 文件放在哪

| 内容 | Linux | macOS | Windows |
|---|---|---|---|
| 配置 | `~/.config/netease/config.yaml` | `~/Library/Application Support/netease/config.yaml` | `%AppData%\netease\config.yaml` |
| 登录态 / 数据库 / 浏览器配置 | `~/.local/share/netease/`（升级沿用旧路径） | `~/Library/Application Support/netease/data/` | `%AppData%\netease\data\` |
| 音轨缓存 | `~/.cache/netease/audio/` | `~/Library/Caches/netease/audio/` | `%LocalAppData%\netease\audio\` |

`--config <path>` 可以指定任意配置文件；`NETEASE_MODE=api|browser` 环境变量等价于 `--mode`。

## 命令与快捷键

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
```

`空格`=播放/暂停，`←/→`=上一首/下一首，`↑/↓`=选择，`[`/`]`=翻页，`l`=歌词，`Ctrl+C`=退出。
扫码弹窗按终端大小自适应，扫码成功会自动消失；`Esc` 取消登录。

## 配置

完整示例见 `config.yaml.example`。常用项：

```yaml
browser:
  type: auto          # auto | chrome | chromium | edge | brave
  headless: false     # browser 模式；无头 Chrome 的音频时钟偏慢，桌面环境建议 false
backend:
  mode: auto          # auto | api | browser
  base_url: "http://127.0.0.1:3000"   # api 模式的服务地址
  level: standard     # standard | exhigh | lossless | hires | jymaster
  player: auto        # auto | mpv | ffplay | browser
  player_path: ""     # 指定播放器可执行文件
  player_args: []     # 追加参数，如 ["--ao=alsa"]
  cache_dir: ""       # 空 = 系统缓存目录/netease/audio
  prefetch: true      # 预下载下一首
api:
  enabled: true
  address: "127.0.0.1:8899"   # 本地 HTTP API（Python SDK 用）
```

## 从源码构建

```bash
make build        # 当前平台 -> bin/netease
make build-all    # 交叉编译 linux/darwin/windows（amd64+arm64）
make release      # 生成 dist/ 下的发布压缩包
make check        # gofmt + vet + test + 跨平台编译检查
make install      # 安装到 ~/.local/bin/netease
```

全部依赖都是纯 Go（SQLite、CDP 客户端均不需要 cgo），所以 `CGO_ENABLED=0` 即可跨平台编译，无需各平台的构建机。

## 常见问题

**没有声音 / 听不到**
- browser 模式：确认用的是 Chromium 系浏览器、且不是无头（`--headless` 会静音或变慢）；无头 Chrome 的音频时钟只有约 0.5 倍速。
- api 模式：`netease --mode api` 启动日志会打印 `audio: <player> player, cache ...`；确认 mpv/ffplay 能被找到（`backend.player_path` 可强制指定）。

**听起来卡顿/慢放，和播放器无关**
```bash
ffplay -nodisp -autoexit some.mp3          # 3 秒的素材是否 3 秒放完？
go test ./internal/audio -run TestAudioDevicePace -v
```
如果设备本身只有 0.2~0.8 倍速，问题在操作系统/声卡（常见于虚拟机：声卡是模拟的，且 buffer 太小）。Linux 上可给 PipeWire 加大 ALSA 周期：
```ini
# ~/.config/wireplumber/wireplumber.conf.d/51-big-period.conf
monitor.alsa.rules = [
  { matches = [ { node.name = "~alsa_output.pci.*" } ]
    actions = { update-props = { api.alsa.period-size = 8192, api.alsa.period-num = 2, api.alsa.headroom = 16384 } } }
]
```
然后 `systemctl --user restart wireplumber pipewire pipewire-pulse`。

**只有 Firefox / 不想装 Chrome**
用 api 模式，全程不需要浏览器。

**搜索没结果或登录失败**
网易云接口只对国内网络稳定；用 api 模式时可在 API 服务侧配代理。

## 项目结构

```
cmd/netease       程序入口（模式选择、配置、装配）
internal/browser  浏览器探测与 chromedp 会话
internal/web      browser 模式：驱动 music.163.com
internal/ncm      api 模式：NetEaseCloudMusicApi 客户端
internal/audio    本地播放器（mpv IPC / ffplay）+ 音轨缓存
internal/core     引擎、状态、命令层、事件总线
internal/tui      Bubble Tea 界面（含扫码弹窗）
internal/qr       终端二维码渲染（按窗口大小自适应）
internal/config   配置与各平台目录
internal/api      本地 HTTP API（Python SDK 入口）
sdk/python        无第三方依赖的 Python SDK
```

## Python SDK

```bash
cd sdk/python && pip install -e .
```
```python
from netease import MusicClient

client = MusicClient()   # 默认 127.0.0.1:8899
client.search("晴天")
client.play(1)
```
详见 [sdk/python/README.md](sdk/python/README.md)。
