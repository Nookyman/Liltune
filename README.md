# netease — 网易云音乐终端播放器

一个 Go 写的终端网易云播放器：搜索、播放、歌词、浏览器登录，跑在 Linux / macOS / Windows 上。

它**直接和 music.163.com 通信**（搜索 / 取播放地址 / 歌词 / 登录），用本机 **mpv 或 ffplay** 出声。**不需要浏览器，也不需要另外跑 API 服务**，无头虚拟机、只装了 Firefox 的机器都能用。

> 本程序不实现音频解码、不代理/上传歌曲、不绕过版权或 DRM。受版权/地区限制、需要会员的歌会提示「拿不到可播放地址」，换一首即可。

## 快速开始

1. 下载对应平台的压缩包并解压（或从源码构建，见下）。
2. 解压后运行**一键安装脚本**，自动检测系统并装好音频解码器（mpv）：
   ```bash
   ./install.sh             # Linux / macOS（自动用 apt / brew 装 mpv）
   .\install.ps1            # Windows（自动用 winget / choco / scoop 装 mpv）
   ```
   （也可以手动装：`sudo apt install mpv` / `brew install mpv` / `winget install shinchiro.mpv`。只要系统里有 mpv 或 ffplay，程序都会自动找到。）
3. 运行：
   ```bash
   ./netease                # Linux / macOS
   netease.exe              # Windows（双击或在终端里运行）
   ```
4. **首次运行会自动打开浏览器登录页**，在浏览器里登录网易云（扫码/手机号/微信都行），登录成功后自动回到终端，然后直接输入歌名回车播放。

登录态会保存到本地数据目录，**一次登录、重启后保持**（下次启动自动登录，不再弹窗）。

首次运行不需要任何配置文件：程序会把配置、缓存、登录态放到各平台的标准目录，并在启动时打印本次使用的播放器。

首次运行的系统提示（未签名的开源二进制，属正常现象）：

- macOS：`xattr -d com.apple.quarantine ./netease`
- Windows：SmartScreen 提示时点「更多信息 → 仍要运行」

## 登录方式（登录一次，长期保持）

**默认：浏览器自动登录。** 启动时若未登录，程序会自动打开一个浏览器窗口，你在里面登录网易云（网易云 App 扫码 / 微信 / 手机号密码都行），登录成功后程序自动读取登录态并保存，下次启动直接进入、不再弹窗。

| 命令 | 说明 |
|---|---|
| `/login` | 打开浏览器登录页（重新登录 / 切换账号） |
| `/login password [账号 密码]` | 账号密码登录（不带参数弹出输入框，密码不回显） |
| `/login cookie MUSIC_U=...` | 粘贴浏览器里的 `MUSIC_U` cookie（兜底，一般用不到） |

> 说明：
> - 登录态保存在本地数据目录的 `ncm_cookie` 文件里，重启后自动读取。
> - 浏览器登录需要一个 Chrome / Edge / Chromium / Brave 浏览器（Windows 自带 Edge）。
> - 网易云现在基本**必须登录才能播放**，且部分歌曲受版权/地区限制。
> - 网易云现在基本**必须登录才能播放**，且部分歌曲受版权/地区限制。

## 命令与快捷键

```text
/login [账号 密码]   登录（默认打开浏览器登录页）
/search 晴天         搜索歌曲
/play 1              播放第 1 个搜索结果
/pause | /resume | /stop
/next | /previous
/mode shuffle        顺序 sequential | 随机 shuffle | 列表循环 loop | 单曲循环 loopone
/add 2               第 2 首加入「我喜欢的音乐」
/playlists           列出我的歌单
/open 1              加载第 1 个歌单（先 /playlists）
/recent              列出最近播放
/playlist            查看当前队列
/lyric               显示歌词（当前行高亮 + 翻译）
/status              播放状态
/help                帮助
```

`空格`=播放/暂停，`←/→`=上一首/下一首，`↑/↓`=选择，`[`/`]`=翻页，`l`=歌词，`Esc`=返回上一级，`Ctrl+C`=退出。

**界面导航**：启动后进入首页（音符 logo + 菜单），用 `↑/↓` 选择「登录 / 搜歌 / 歌单」，`Enter` 进入。搜歌页 `a` 把选中歌曲加入歌单；播放时歌词会显示在顶部，按 `l` 进入全屏歌词页。

## 配置

完整示例见 `config.yaml.example`。常用项：

```yaml
backend:
  level: standard     # standard | exhigh | lossless | hires | jymaster
  player: auto        # auto | mpv | ffplay
  player_path: ""     # 指定播放器可执行文件，如 /usr/bin/mpv
  player_args: []     # 追加参数，如 ["--ao=alsa"]
  cache_dir: ""       # 空 = 系统缓存目录/netease/audio
  prefetch: true      # 预下载下一首
```

## 文件放在哪

| 内容 | Linux | macOS | Windows |
|---|---|---|---|
| 配置 | `~/.config/netease/config.yaml` | `~/Library/Application Support/netease/config.yaml` | `%AppData%\netease\config.yaml` |
| 登录态 / 数据库 | `~/.local/share/netease/`（或 `~/.config/netease/data/`） | `~/Library/Application Support/netease/data/` | `%AppData%\netease\data\` |
| 音轨缓存 | `~/.cache/netease/audio/` | `~/Library/Caches/netease/audio/` | `%LocalAppData%\netease\audio\` |

`--config <path>` 可以指定任意配置文件。

## 从源码构建

```bash
make build        # 当前平台 -> bin/netease
make build-all    # 交叉编译 linux/darwin/windows（amd64+arm64）
make release      # 生成 dist/ 下的发布压缩包（含安装脚本）
make check        # gofmt + vet + test + 跨平台编译检查
make install      # 安装到 ~/.local/bin/netease
```

全部依赖都是纯 Go（SQLite 等均不需要 cgo），所以 `CGO_ENABLED=0` 即可跨平台编译。

## 常见问题

**没有声音 / 听不到**
- 启动日志会打印 `audio: mpv player` 或 `audio: ffplay player`；确认 mpv/ffplay 能被找到（`backend.player_path` 可强制指定）。
- 推荐 mpv（FLAC/无损、精确进度、真正的暂停）；Windows 上 ffplay 无法暂停，请优先用 mpv。

**听起来卡顿/慢放（常见于虚拟机）**
```bash
ffplay -nodisp -autoexit some.mp3          # 3 秒的素材是否 3 秒放完？
go test ./internal/audio -run TestAudioDevicePace -v
```
如果设备本身只有 0.2~0.8 倍速，问题在操作系统/声卡（虚拟机声卡是模拟的、buffer 太小）。Linux 上可给 PipeWire 加大 ALSA 周期：
```ini
# ~/.config/wireplumber/wireplumber.conf.d/51-big-period.conf
monitor.alsa.rules = [
  { matches = [ { node.name = "~alsa_output.pci.*" } ]
    actions = { update-props = { api.alsa.period-size = 8192, api.alsa.period-num = 2, api.alsa.headroom = 16384 } } }
]
```
然后 `systemctl --user restart wireplumber pipewire pipewire-pulse`。

**登录失败 / 搜索没结果**
- 网易云接口只对国内网络稳定；境外网络请在系统层面配代理。
- 浏览器登录需要一个 Chrome / Edge / Chromium / Brave（Windows 自带 Edge）。
- 兜底：用浏览器登录 music.163.com，从 DevTools 里复制 `MUSIC_U`，然后 `/login cookie MUSIC_U=...`。

## 项目结构

```
cmd/netease       程序入口（配置、装配、启动、自动登录）
internal/direct   直连 music.163.com 的客户端（weapi 加密 + 公开接口）
internal/ncm      音乐源控制器（搜索/播放/队列/歌词/登录/喜欢）
internal/browser  浏览器探测 + chromedp 登录页驱动
internal/audio    本地播放器（mpv IPC / ffplay）+ 音轨缓存
internal/core     引擎、状态、命令层、事件总线
internal/tui      Bubble Tea 界面
internal/config   配置与各平台目录
internal/api      本地 HTTP API（Python SDK 入口）
install.sh        Linux/macOS 一键安装脚本（自动装 mpv）
install.ps1       Windows 一键安装脚本（自动装 mpv）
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
