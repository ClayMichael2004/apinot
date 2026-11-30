#!/usr/bin/env bash
# APIPulse Zero-Sudo Installer
# Installs apipulse into ~/.local/bin (no root/sudo required)

set -e

INSTALL_DIR="${HOME}/.local/bin"
mkdir -p "${INSTALL_DIR}"

REPO="ClayMichael2004/c1Ay"
VERSION="latest"

echo "⚡ Installing APIPulse CLI into ${INSTALL_DIR}..."

# Detect OS and Architecture
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "${ARCH}" in
    x86_64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) echo "❌ Unsupported architecture: ${ARCH}"; exit 1 ;;
esac

case "${OS}" in
    linux) OS="linux" ;;
    darwin) OS="darwin" ;;
    *) echo "❌ Unsupported OS: ${OS}"; exit 1 ;;
esac

TARGET="${INSTALL_DIR}/apipulse"

# If building from local repo, copy current binary
if [ -f "./bin/apipulse" ]; then
    cp ./bin/apipulse "${TARGET}"
    chmod +x "${TARGET}"
    echo "✓ Installed local build to ${TARGET}"
else
    # Fallback to Go install if Go is present, or direct download
    if command -v go >/dev/null 2>&1; then
        echo "Building from source via Go..."
        GOBIN="${INSTALL_DIR}" go install github.com/${REPO}/cmd/apipulse@latest
    else
        echo "❌ Please install Go or build the binary using: go build -o bin/apipulse ./cmd/apipulse"
        exit 1
    fi
fi

# Ensure ~/.local/bin is on PATH
if [[ ":$PATH:" != *":${INSTALL_DIR}:"* ]]; then
    echo ""
    echo "⚠️  Note: ${INSTALL_DIR} is not in your PATH."
    echo "Add this to your ~/.bashrc or ~/.zshrc:"
    echo "  export PATH=\"\$HOME/.local/bin:\$PATH\""
    echo ""
fi

echo "✨ APIPulse successfully installed!"
echo "Run 'apipulse --help' to get started."
