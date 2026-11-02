#!/bin/sh
# Install Google Chrome (official .deb) into WSL Ubuntu. Requires sudo.
#
# Ubuntu 24.04 ships Chromium only as a snap, which does not run reliably in
# WSL2, so we install Chrome's official .deb instead. Chrome bundles the
# AAC/H.264 codecs NetEase Cloud Music needs for audio playback.
#
# POSIX sh compatible (works with `sh` and `bash`).
set -u

TMP_DEB="/tmp/google-chrome-stable_current_amd64.deb"
URL="https://dl.google.com/linux/direct/google-chrome-stable_current_amd64.deb"
UA="Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

echo ">> Downloading Google Chrome ..."
if command -v curl >/dev/null 2>&1; then
  curl -fL -A "$UA" "$URL" -o "$TMP_DEB" || { echo "error: download failed" >&2; exit 1; }
elif command -v wget >/dev/null 2>&1; then
  wget -U "$UA" "$URL" -O "$TMP_DEB" || { echo "error: download failed" >&2; exit 1; }
else
  echo "error: neither curl nor wget is installed" >&2
  exit 1
fi

echo ">> Installing (this step asks for your sudo password) ..."
# dpkg installs the package; apt-get -f then pulls in any missing dependencies.
sudo dpkg -i "$TMP_DEB" || true
sudo apt-get update
sudo apt-get install -f -y

rm -f "$TMP_DEB"
echo ">> Done. Verify with: google-chrome --version"
