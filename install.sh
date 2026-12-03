#!/usr/bin/env bash
# apinot Zero-Sudo, Zero-Clone Installer
# Installs prebuilt static binary into ~/.local/bin/apinot (no GitHub visit, no git clone, no sudo required).

set -euo pipefail

INSTALL_DIR="${APINOT_INSTALL_DIR:-${HOME}/.local/bin}"
mkdir -p "${INSTALL_DIR}"

REPO="${APINOT_REPO:-ClayMichael2004/apinot}"
# Can be overridden to a custom CDN/domain e.g. APINOT_BASE_URL=https://apinot.dev/releases
BASE_URL="${APINOT_BASE_URL:-https://github.com/${REPO}/releases/latest/download}"

RAW_OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
RAW_ARCH="$(uname -m)"

case "${RAW_ARCH}" in
    x86_64|amd64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *) echo "Error: unsupported architecture ${RAW_ARCH}" >&2; exit 1 ;;
esac

case "${RAW_OS}" in
    linux)
        OS="linux"
        BIN_NAME="apinot"
        ARCHIVE="apinot_${OS}_${ARCH}.tar.gz"
        ;;
    darwin)
        OS="darwin"
        BIN_NAME="apinot"
        ARCHIVE="apinot_${OS}_${ARCH}.tar.gz"
        ;;
    mingw*|msys*|cygwin*)
        OS="windows"
        BIN_NAME="apinot.exe"
        ARCHIVE="apinot_windows_${ARCH}.zip"
        ;;
    *)
        echo "Error: unsupported OS ${RAW_OS}" >&2
        exit 1
        ;;
esac

TARGET="${INSTALL_DIR}/${BIN_NAME}"
echo "apinot CLI Installer -> ${TARGET}"

# 1. Local build shortcut (when invoked from project root with ./bin/apinot)
if [ -f "./bin/${BIN_NAME}" ]; then
    cp "./bin/${BIN_NAME}" "${TARGET}.new"
    chmod +x "${TARGET}.new"
    mv -f "${TARGET}.new" "${TARGET}"
    echo "Installed local build to ${TARGET}"
    exit 0
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

ARCHIVE_URL="${BASE_URL}/${ARCHIVE}"
CHECKSUMS_URL="${BASE_URL}/checksums.txt"

# 2. Download prebuilt binary + verify SHA-256 checksum (requires curl; zero Go/Git needed)
if ! command -v curl >/dev/null 2>&1; then
    echo "Error: curl is required to install apinot." >&2
    exit 1
fi

if curl -fsSL "${ARCHIVE_URL}" -o "${TMP_DIR}/${ARCHIVE}" 2>/dev/null; then
    if curl -fsSL "${CHECKSUMS_URL}" -o "${TMP_DIR}/checksums.txt" 2>/dev/null; then
        if command -v sha256sum >/dev/null 2>&1; then
            (cd "${TMP_DIR}" && grep " ${ARCHIVE}\$" checksums.txt | sha256sum -c - >/dev/null)
            echo "Verified SHA-256 checksum for ${ARCHIVE}"
        elif command -v shasum >/dev/null 2>&1; then
            (cd "${TMP_DIR}" && grep " ${ARCHIVE}\$" checksums.txt | shasum -a 256 -c - >/dev/null)
            echo "Verified SHA-256 checksum for ${ARCHIVE}"
        fi
    fi

    if [ "${OS}" = "windows" ]; then
        if command -v unzip >/dev/null 2>&1; then
            unzip -oq "${TMP_DIR}/${ARCHIVE}" -d "${TMP_DIR}"
        elif command -v powershell.exe >/dev/null 2>&1; then
            WIN_ARCHIVE="$(cygpath -w "${TMP_DIR}/${ARCHIVE}")"
            WIN_DEST="$(cygpath -w "${TMP_DIR}")"
            powershell.exe -NoProfile -Command "Expand-Archive -Path '${WIN_ARCHIVE}' -DestinationPath '${WIN_DEST}' -Force"
        else
            echo "Error: unzip or PowerShell is required to extract ${ARCHIVE}." >&2
            exit 1
        fi
    else
        tar -xzf "${TMP_DIR}/${ARCHIVE}" -C "${TMP_DIR}"
    fi

    cp "${TMP_DIR}/${BIN_NAME}" "${TARGET}.new"
    chmod +x "${TARGET}.new"
    mv -f "${TARGET}.new" "${TARGET}"
    echo "Installed prebuilt ${BIN_NAME} binary to ${TARGET}"
elif command -v go >/dev/null 2>&1; then
    # 3. Fallback if release asset isn't published yet: download tarball without git clone and build statically
    echo "Prebuilt release not found; building from source tarball..."
    curl -fsSL "https://github.com/${REPO}/archive/refs/heads/main.tar.gz" -o "${TMP_DIR}/src.tar.gz"
    tar -xzf "${TMP_DIR}/src.tar.gz" -C "${TMP_DIR}"
    SRC_DIR="$(find "${TMP_DIR}" -mindepth 1 -maxdepth 1 -type d | head -n 1)"
    (cd "${SRC_DIR}" && CGO_ENABLED=0 GOOS="${OS}" GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${TARGET}.new" ./cmd/apinot)
    chmod +x "${TARGET}.new"
    mv -f "${TARGET}.new" "${TARGET}"
    echo "Built and installed ${BIN_NAME} to ${TARGET}"
else
    echo "Error: no prebuilt release binary available at ${ARCHIVE_URL} and Go is not installed." >&2
    exit 1
fi

if [[ ":${PATH}:" != *":${INSTALL_DIR}:"* ]]; then
    echo ""
    echo "Note: ${INSTALL_DIR} is not in your PATH."
    echo "Add this line to ~/.bashrc or ~/.zshrc:"
    echo "  export PATH=\"\$HOME/.local/bin:\$PATH\""
fi

echo "Done. Run '${BIN_NAME} --help' to get started."
