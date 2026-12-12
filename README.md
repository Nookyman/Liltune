# Liltune

Liltune 是一个用 Go 编写的非官方终端音乐播放器。它直接访问网易云音乐服务，用本机的 mpv 或 ffplay 播放音频。你可以在终端里扫码登录、搜索歌曲、浏览歌单和查看同步歌词，也可以通过本地 HTTP API 控制播放。

![Liltune 终端播放器效果演示](./liltune.gif)

本项目的交互和播放设计参考了 [darknessomi/musicbox](https://github.com/darknessomi/musicbox.git)。感谢原作者和贡献者。Liltune 与网易及 MusicBox 项目没有官方隶属关系。

## 安装与启动

下面的命令适用于 x86-64 电脑。先解压对应的压缩包，在解压目录打开终端。发布包没有捆绑音频播放器，推荐安装 mpv。运行编译版无需安装 Go、Python 或浏览器。

### Windows 10 / 11

解压 `liltune-windows-amd64.zip`，在 PowerShell 里运行：

```powershell
.\install.ps1
.\liltune.exe
```

脚本通过 winget、Chocolatey 或 Scoop 安装 mpv。若脚本执行受限，可以直接将可信来源的 `mpv.exe` 和配套文件放在 `liltune.exe` 旁边，再启动播放器。安装后找不到命令时，请重新打开终端。Windows 下暂停和恢复需要 mpv。

### Linux Mint / Ubuntu / Debian 13

Linux Mint 22.x、Ubuntu 24.04 和 Debian 13 共用静态编译的 `liltune-linux-amd64.tar.gz`。在有音频输出的桌面会话里运行：

```bash
sudo apt update
sudo apt install mpv
./liltune
```

Linux Mint 用户可以在文件管理器中解压，在解压目录右键选择「在终端中打开」。如果文件系统没有保留执行权限，请先执行 `chmod +x ./liltune`。

也可以运行 `bash install.sh` 安装依赖并将程序复制到 `~/.local/bin/liltune`。只安装依赖用 `bash install.sh --deps-only`。

界面采用经典红色主题，当前歌曲、同步歌词和选中项以红色高亮。支持真彩色的终端能更准确地显示配色。

## 播放第一首歌

1. 用 ↑ ↓ 选择「登录」，按 Enter 后使用网易云音乐 App 扫码确认。
2. 回到首页选择「搜歌」，输入歌名或歌手名，按 Enter 搜索。
3. 输入框为空时，用 ↑ ↓ 选择结果，再按 Enter 播放。歌名下方会自动显示当前歌词，随播放进度逐句更新。按 Tab 查看完整歌词。

| 场景 | 操作 |
| --- | --- |
| 搜歌页输入框为空 | 空格暂停或恢复，← → 切换上一首或下一首 |
| 搜索结果翻页 | `[` 上一页，`]` 下一页 |
| 返回或退出 | Esc 返回，Ctrl+C 退出 |
| 按序号播放 | 在搜歌框输入 `/play 2` 播放当前结果的第 2 首 |
| 切换播放模式 | 按 F2 循环切换，当前模式显示在界面上。也可以在搜歌框输入 `/mode 随机` 等命令 |
| 歌单和历史 | `/playlists` 列出歌单，`/open 1` 打开第一个，`/recent` 查看最近播放 |
| 更多命令 | 在搜歌框输入 `/help` |

### 播放模式

默认使用列表循环。按 F2 可按下表顺序切换，重启后会恢复上次选择的模式。若终端占用 F2，可以在搜歌框输入 `/mode next`，或直接指定模式。

| 模式 | 命令 | 播放行为 |
| --- | --- | --- |
| 列表循环 | `/mode loop` 或 `/mode 列表循环` | 末曲结束后从第一首继续 |
| 随机播放 | `/mode shuffle` 或 `/mode 随机` | 有多首歌曲时避开当前曲目 |
| 顺序播放 | `/mode sequential` 或 `/mode 顺序` | 播完最后一首停止 |
| 单曲循环 | `/mode loopone` 或 `/mode 单曲循环` | 自然结束时重复当前歌曲，手动切歌仍有效 |

## 配置和旧版迁移

首次启动可直接使用默认值。需要调整时，复制 [config.yaml.example](config.yaml.example) 到下表的配置位置，或使用 `--config 文件路径` 指定配置。

| 内容 | Linux 默认位置 | Windows 默认位置 |
| --- | --- | --- |
| 配置文件 | `~/.config/liltune/config.yaml` | `%APPDATA%\liltune\config.yaml` |
| 登录凭据和队列 | `~/.config/liltune/data/` | `%APPDATA%\liltune\data\` |
| 音频缓存 | `~/.cache/liltune/audio/` | `%LOCALAPPDATA%\liltune\audio\` |

Linux 遵循 XDG 目录设置。如果已有 `~/.local/share/liltune/`，程序会优先使用它保存数据。

从旧版 `netease` 升级时，程序不会自动移动旧文件。退出旧版，复制需要的配置，重新扫码即可。若要保留队列，将旧数据目录中的 `netease.db` 复制为新数据目录中的 `liltune.db`，避免覆盖已有数据库。旧版 Linux 数据也可能在 `~/.local/share/netease/`。请勿提交登录文件 `ncm_cookie`、数据库或音频缓存。

新版将队列和播放模式分别保存在数据目录的 `queue.json` 和 `playback_mode` 中。如果目录里已有旧版 `liltune.db`，启动时会尝试通过系统中的 `sqlite3` 或 Python 3 导入尚未保存的设置。

### WSLg 下有电流声或爆音

当 `PULSE_SERVER` 指向 `/mnt/wslg/PulseServer` 时，播放器默认使用 44.1 kHz、16 位双声道输出，mpv 的 PulseAudio 设备缓冲设为 250 毫秒。其他 Linux 桌面沿用原有输出设置。若仍有断续杂音，可以在现有的 `backend` 下设置 `player: mpv` 和 `player_args: ["--pulse-buffer=400"]`，重启后试听。缓冲越大，操作到听到声音的延迟可能越长。

同一首本地歌曲也可以用 Windows 版对照试听，帮助判断问题是否出在 WSLg 音频转发上。

### 播放卡顿或没有声音

- 先运行 `mpv --version`，再用 mpv 播放本地音频确认输出设备可用。WSL、远程终端和容器需要单独配置音频输出。
- 网络较慢时，先使用默认音质 `standard`。播放器优先读取完整缓存，未命中时通过临时本机回环地址边播边存，播放与缓存共用一次传输。当前歌曲接收完整后才开始预取下一首。切歌会取消旧的缓存任务。
- 可设置 `backend.prefetch: false` 关闭下一首预取。当前歌曲仍会缓存。若系统禁止本机监听，程序会直接串流并跳过本次缓存和预取。随机和单曲循环模式不预取其他歌曲。
- 试听片段不会作为整曲播放。首选音质只有试听时，会尝试同一登录账号可用的标准音质全曲，从头播放以避免中途换流。若接口只提供片段，会提示不可用。
- 音频缓存按登录会话、首选音质和歌曲 ID 隔离，旧版缓存会自动跳过，程序启动时按约 2 GiB 的预算清理旧文件。请为缓存指定独立目录。
- 只有部分歌曲无法播放时，请检查登录状态、地区和账号权限。第三方接口变化也可能影响服务。

## 本地 API 和 Python

默认监听 `127.0.0.1:8899`。运行 `liltune --api-only` 可关闭终端界面，仍需安装音频播放器。访问 `http://127.0.0.1:8899/api/health` 检查服务。API 没有身份验证，请仅在可信本机使用。不需要时在配置文件中设置 `api.enabled: false`。

[Python SDK 使用说明](sdk/python/README.md) 包含安装方式和例子。新版导入语句为 `from liltune import MusicClient`。

## 从源码构建

使用 [go.mod](go.mod) 指定的 Go 版本或兼容的新版本。Windows 可直接执行 `go build -o liltune.exe ./cmd/liltune`。Linux 下运行：

```bash
go test ./...
go vet ./...
make build
./bin/liltune --version
make release UNIX_TARGETS=linux-amd64 WINDOWS_TARGETS=windows-amd64
```

打包需要 Make、tar 和 zip。输出位于 `dist/liltune-<版本>/`。原生播放测试使用本地生成的音频和本地 HTTP 服务，没有安装对应播放器时会跳过。无需真实账号。

## 参考项目与许可

本项目参考了 [MusicBox 的播放器实现](https://github.com/darknessomi/musicbox/blob/master/NEMbox/player.py)，包括终端播放队列、歌曲地址处理和后台缓存思路。

服务名称用于说明兼容性。商标、音乐和歌词归各自权利人所有。请遵守服务条款，仅播放和缓存有权访问的内容。
