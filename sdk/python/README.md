# netease Python SDK

通过 Go 内核的本地 HTTP API 控制网易云音乐网页播放器。SDK 零依赖（仅标准库）。

## 安装

```bash
cd sdk/python
pip install -e .
```

或直接把 `netease/` 目录加入 `PYTHONPATH`。

## 使用

先启动 Go 内核（默认监听 `127.0.0.1:8899`）：

```bash
netease            # 交互式 TUI
netease --api-only # 仅启动 HTTP API
```

然后：

```python
from netease import MusicClient

client = MusicClient()          # 默认 127.0.0.1:8899

client.search("晴天")           # 返回歌曲列表 (list[dict])
client.play(1)                  # 播放第 1 首
client.pause()
client.resume()
client.next()
client.previous()
client.mode("shuffle")          # sequential | shuffle | loop | loopone
client.add(2)                   # 第 2 首加入"我喜欢的音乐"
client.status()                 # 当前播放状态
client.lyrics()                 # 当前歌词
```
