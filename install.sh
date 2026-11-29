#!/usr/bin/env bash
# netease 一键安装脚本（Linux / macOS）
#
# 自动检测系统环境，安装依赖（音频解码器 mpv + 浏览器 Chrome/Chromium），
# 并把 netease 安装到 ~/.local/bin。用法：
#
#   ./install.sh               # 安装依赖（mpv + 浏览器）+ netease
#   ./install.sh --deps-only   # 只装依赖，不动 netease
#
set -eu

say()  { printf '\033[1;36m[netease]\033[0m %s\n' "$*"; }
err()  { printf '\033[1;31m[netease]\033[0m %s\n' "$*" >&2; }

DEPS_ONLY=false
if [ "${1:-}" = "--deps-only" ] || [ "${1:-}" = "--player-only" ]; then
  DEPS_ONLY=true
fi

OS="$(uname -s)"
say "检测到系统: $OS"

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
        say "使用 apt 安装 mpv（Debian/Ubuntu）..."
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

install_browser() {
  # 已装 Chromium 系浏览器就直接返回
  for b in chromium chromium-browser google-chrome google-chrome-stable brave-browser brave; do
    if command -v "$b" >/dev/null 2>&1; then
      say "已检测到浏览器: $(command -v "$b")"
      return 0
    fi
  done
  # 也检查 snap 路径（Ubuntu 的 snap chromium）
  if [ -x /snap/bin/chromium ]; then
    say "已检测到浏览器: /snap/bin/chromium"
    return 0
  fi

  say "未检测到浏览器（登录需要 Chrome/Chromium/Edge/Brave），正在安装 Chromium..."
  case "$OS" in
    Linux)
      if command -v apt-get >/dev/null 2>&1; then
        SUDO=""
        [ "$(id -u)" -ne 0 ] && SUDO="sudo"
        $SUDO apt-get update -y || true
        if $SUDO apt-get install -y chromium 2>/dev/null; then
          return 0
        fi
        if $SUDO apt-get install -y chromium-browser 2>/dev/null; then
          return 0
        fi
        # Ubuntu 的 chromium 是 snap（WSL 里 snapd 通常不可用），改下载安装 Google Chrome
        say "apt 无法安装 Chromium（Ubuntu 用 snap，WSL 里通常不可用），改为下载安装 Google Chrome..."
        TMP_DEB="$(mktemp --suffix=.deb)"
        DL=""
        if command -v curl >/dev/null 2>&1; then
          DL="curl -fsSL -o $TMP_DEB"
        elif command -v wget >/dev/null 2>&1; then
          DL="wget -q -O $TMP_DEB"
        fi
        if [ -n "$DL" ] && $DL https://dl.google.com/linux/direct/google-chrome-stable_current_amd64.deb; then
          $SUDO apt-get install -y "$TMP_DEB" 2>/dev/null || $SUDO dpkg -i "$TMP_DEB" || true
          rm -f "$TMP_DEB"
        else
          rm -f "$TMP_DEB"
          err "下载 Chrome 失败，请手动安装 Chrome 或 Chromium。"
          return 1
        fi
      elif command -v dnf >/dev/null 2>&1; then
        sudo dnf install -y chromium
      elif command -v pacman >/dev/null 2>&1; then
        sudo pacman -S --noconfirm chromium
      elif command -v apk >/dev/null 2>&1; then
        sudo apk add chromium
      else
        err "无法识别当前 Linux 发行版的包管理器，请手动安装 Chromium。"
        return 1
      fi
      ;;
    Darwin)
      if command -v brew >/dev/null 2>&1; then
        brew install --cask chromium 2>/dev/null || brew install --cask google-chrome
      else
        err "未安装 Homebrew，请手动安装 Chrome 或 Chromium。"
        return 1
      fi
      ;;
  esac
}

install_player
install_browser

# 验证音频解码器
if command -v mpv >/dev/null 2>&1 || command -v ffplay >/dev/null 2>&1; then
  say "✅ 音频解码器已就绪"
else
  err "安装命令执行了，但仍未检测到 mpv/ffplay，请手动检查。"
  exit 1
fi

# 验证浏览器
HAS_BROWSER=false
for b in chromium chromium-browser google-chrome google-chrome-stable brave-browser brave; do
  command -v "$b" >/dev/null 2>&1 && HAS_BROWSER=true
done
[ -x /snap/bin/chromium ] && HAS_BROWSER=true
if [ "$HAS_BROWSER" = true ]; then
  say "✅ 浏览器已就绪"
else
  say "⚠️ 仍未检测到浏览器。请手动安装 Chrome："
  say "   https://www.google.com/chrome/ （下载 .deb 后 sudo dpkg -i 安装）"
fi

# 可选：把同目录的 netease 安装到 ~/.local/bin
if [ "$DEPS_ONLY" = false ]; then
  SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
  BIN=""
  if [ "$OS" = "Linux" ]; then
    BIN="$SCRIPT_DIR/bin/netease-linux-amd64"
    [ -f "$BIN" ] || BIN="$SCRIPT_DIR/netease-linux-amd64"
  elif [ "$OS" = "Darwin" ]; then
    BIN="$SCRIPT_DIR/bin/netease-darwin-arm64"
    [ -f "$BIN" ] || BIN="$SCRIPT_DIR/netease-darwin-arm64"
  fi

  if [ -n "$BIN" ] && [ -f "$BIN" ]; then
    mkdir -p "$HOME/.local/bin"
    install -m 0755 "$BIN" "$HOME/.local/bin/netease"
    say "✅ netease 已安装到 $HOME/.local/bin/netease"
    if ! printf '%s' "$PATH" | tr ':' '\n' | grep -qx "$HOME/.local/bin"; then
      say "提示：把 $HOME/.local/bin 加入 PATH 后即可直接运行 netease，例如："
      say "  echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> ~/.bashrc"
    fi
  else
    say "未在当前目录找到 netease 可执行文件（跳过，不影响播放器安装）。"
  fi
fi

say "完成。运行 netease 后首次启动会自动打开浏览器登录页，登录一次即可。"
