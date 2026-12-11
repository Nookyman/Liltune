#!/usr/bin/env bash
# liltune 一键安装脚本（Linux / macOS）
#
# 安装 mpv 和当前平台的 liltune。使用 --deps-only 只检查或安装播放器。
set -eu

say()  { printf '\033[1;36m[liltune]\033[0m %s\n' "$*"; }
err()  { printf '\033[1;31m[liltune]\033[0m %s\n' "$*" >&2; }

DEPS_ONLY=false
if [ "${1:-}" = "--deps-only" ] || [ "${1:-}" = "--player-only" ]; then
  DEPS_ONLY=true
fi

OS="$(uname -s)"
DISTRO="$OS"
if [ "$OS" = Linux ] && [ -r /etc/os-release ]; then
  DISTRO="$(. /etc/os-release; printf '%s' "${PRETTY_NAME:-Linux}")"
fi
say "检测到系统: $DISTRO"

install_player() {
  # 已装 mpv/ffplay 就直接返回
  if command -v mpv >/dev/null 2>&1; then
    say "已检测到 mpv: $(command -v mpv)"
    return 0
  fi
  if command -v ffplay >/dev/null 2>&1; then
    say "已检测到 ffplay: $(command -v ffplay)"
    return 0
  fi

  case "$OS" in
    Linux)
      if command -v apt-get >/dev/null 2>&1; then
        say "使用 apt-get 为 $DISTRO 安装 mpv..."
        if [ "$(id -u)" -eq 0 ]; then
          apt-get update -y && apt-get install -y mpv
        else
          sudo apt-get update -y && sudo apt-get install -y mpv
        fi
      elif command -v dnf >/dev/null 2>&1; then
        say "使用 dnf 安装 mpv（Fedora/RHEL）..."
        sudo dnf install -y mpv
      elif command -v pacman >/dev/null 2>&1; then
        say "使用 pacman 安装 mpv（Arch）..."
        sudo pacman -S --noconfirm mpv
      elif command -v apk >/dev/null 2>&1; then
        say "使用 apk 安装 mpv（Alpine）..."
        sudo apk add mpv
      else
        err "无法识别当前 Linux 发行版的包管理器，请手动安装 mpv 或 ffmpeg。"
        return 1
      fi
      ;;
    Darwin)
      if command -v brew >/dev/null 2>&1; then
        say "使用 Homebrew 安装 mpv..."
        brew install mpv
      else
        err "未安装 Homebrew。请先安装 Homebrew（https://brew.sh），或手动安装 mpv。"
        return 1
      fi
      ;;
    *)
      err "暂不支持的系统: $OS（Windows 请运行 install.ps1）"
      return 1
      ;;
  esac
}

install_player

# 验证音频解码器
if command -v mpv >/dev/null 2>&1 || command -v ffplay >/dev/null 2>&1; then
  say "✅ 音频解码器已就绪"
else
  err "安装命令执行了，但仍未检测到 mpv/ffplay，请手动检查。"
  exit 1
fi

# 可选：把同目录的 liltune 安装到 ~/.local/bin
if [ "$DEPS_ONLY" = false ]; then
  SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) err "不支持的架构"; exit 1 ;;
  esac
  target="liltune-$(uname -s | tr '[:upper:]' '[:lower:]')-$arch"
  BIN="$SCRIPT_DIR/liltune"
  for candidate in "$SCRIPT_DIR/bin/liltune" "$SCRIPT_DIR/bin/$target" "$SCRIPT_DIR/$target"; do
    [ ! -f "$BIN" ] && [ -f "$candidate" ] && BIN="$candidate"
  done
  if [ -n "$BIN" ] && [ -f "$BIN" ]; then
    mkdir -p "$HOME/.local/bin"
    install -m 0755 "$BIN" "$HOME/.local/bin/liltune"
    say "✅ liltune 已安装到 $HOME/.local/bin/liltune"
    if ! printf '%s' "$PATH" | tr ':' '\n' | grep -qx "$HOME/.local/bin"; then
      say "提示：把 $HOME/.local/bin 加入 PATH 后即可直接运行 liltune，例如："
      say "  echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> ~/.bashrc"
    fi
  else
    say "未在当前目录找到 liltune 可执行文件（跳过，不影响播放器安装）。"
  fi
fi

say "运行 liltune 后输入 /login 扫码登录。"
