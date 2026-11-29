# netease 一键安装脚本（Windows）
#
# 自动检测 winget / choco / scoop，安装 mpv。用法：
#   powershell -ExecutionPolicy Bypass -File .\install.ps1
# 或右键「使用 PowerShell 运行」。

$ErrorActionPreference = "Stop"

function Say($m) { Write-Host "[netease] $m" -ForegroundColor Cyan }
function Err($m) { Write-Host "[netease] $m" -ForegroundColor Red }

Say "检测到系统: Windows"

# 已装 mpv/ffplay 就直接返回
$mpv = Get-Command mpv -ErrorAction SilentlyContinue
$ffplay = Get-Command ffplay -ErrorAction SilentlyContinue
if ($mpv) { Say "已检测到 mpv: $($mpv.Source)"; exit 0 }
if ($ffplay) { Say "已检测到 ffplay: $($ffplay.Source)"; exit 0 }

if (Get-Command winget -ErrorAction SilentlyContinue) {
    Say "使用 winget 安装 mpv..."
    winget install --id shinchiro.mpv -e --accept-package-agreements --accept-source-agreements
} elseif (Get-Command choco -ErrorAction SilentlyContinue) {
    Say "使用 Chocolatey 安装 mpv..."
    choco install mpv -y
} elseif (Get-Command scoop -ErrorAction SilentlyContinue) {
    Say "使用 Scoop 安装 mpv..."
    scoop install mpv
} else {
    Err "未检测到 winget / choco / scoop。"
    Err "请手动安装 mpv：在 Microsoft Store 里打开「应用安装程序」（App Installer），"
    Err "然后运行:  winget install shinchiro.mpv"
    exit 1
}

# 验证
$mpv = Get-Command mpv -ErrorAction SilentlyContinue
$ffplay = Get-Command ffplay -ErrorAction SilentlyContinue
if ($mpv -or $ffplay) {
    Say "音频解码器已就绪 ✅"
} else {
    Err "安装命令执行了，但仍未检测到 mpv/ffplay（可能需要重开终端刷新 PATH）。"
    exit 1
}

Say "完成。运行 netease.exe 后输入 /login 扫码登录即可。"
