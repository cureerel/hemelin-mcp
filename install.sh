#!/usr/bin/env bash
set -euo pipefail

OS_RAW="$(uname -s)"
ARCH_RAW="$(uname -m)"

case "$OS_RAW" in
  Darwin) OS="darwin" ;;
  Linux)  OS="linux" ;;
  *)
    echo "Unsupported OS: $OS_RAW (for Windows, download hemelin-mcp-windows-amd64.exe from GitHub Releases)" >&2
    exit 1
    ;;
esac

case "$ARCH_RAW" in
  arm64|aarch64) ARCH="arm64" ;;
  x86_64|amd64)  ARCH="amd64" ;;
  *)
    echo "Unsupported architecture: $ARCH_RAW" >&2
    exit 1
    ;;
esac

BIN_NAME="hemelin-mcp-${OS}-${ARCH}"
URL="https://github.com/cureerel/hemelin-mcp/releases/latest/download/${BIN_NAME}"

echo "Downloading ${BIN_NAME}..."
curl -fsSL "$URL" -o ./hemelin-mcp
chmod +x ./hemelin-mcp

echo ""
echo "Installed: $(pwd)/hemelin-mcp"
echo "Next (choose one):"
echo "  1) Browser login link: ./hemelin-mcp --login"
echo "  2) Manual STS key:     ./hemelin-mcp --set-sts hm_sts_..."
echo "  3) Check auth status:  ./hemelin-mcp --status"
