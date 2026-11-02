#!/usr/bin/env bash
# Install the latest Go toolchain to ~/.local/go (no sudo required).
#
# Uses golang.google.cn (Google's China mirror) because go.dev and
# dl.google.com are unreachable/rate-limited from many CN networks.
set -euo pipefail

GO_VERSION="${GO_VERSION:-}"
INSTALL_DIR="${HOME}/.local"
MIRROR="https://golang.google.cn"

if [ -z "$GO_VERSION" ]; then
  echo "Fetching latest Go version (via ${MIRROR})..."
  GO_VERSION="$(curl -4 -fsSL "${MIRROR}/VERSION?m=text" | head -1)"
fi
GO_VERSION="${GO_VERSION#go}"

OS="linux"
ARCH="amd64"
TARBALL="go${GO_VERSION}.${OS}-${ARCH}.tar.gz"
URL="${MIRROR}/dl/${TARBALL}"

echo "Installing Go ${GO_VERSION} -> ${INSTALL_DIR}/go"

mkdir -p "${INSTALL_DIR}"
cd /tmp
curl -4 -fL "${URL}" -o "${TARBALL}"

rm -rf "${INSTALL_DIR}/go"
tar -C "${INSTALL_DIR}" -xzf "${TARBALL}"
rm -f "${TARBALL}"

# Persist PATH + module proxy (proxy.golang.org is also blocked on CN networks).
PROFILE="${HOME}/.bashrc"
if ! grep -q '\.local/go/bin' "${PROFILE}" 2>/dev/null; then
  {
    echo ''
    echo '# Go (installed by netease/scripts/install-go.sh)'
    echo 'export PATH="$HOME/.local/go/bin:$PATH"'
  } >> "${PROFILE}"
fi

"${INSTALL_DIR}/go/bin/go" env -w GOPROXY="https://goproxy.cn,direct"
"${INSTALL_DIR}/go/bin/go" env -w GOSUMDB="sum.golang.google.cn"

echo "Installed:"
"${INSTALL_DIR}/go/bin/go" version
echo "Done. PATH entry added to ~/.bashrc; GOPROXY set to goproxy.cn."
