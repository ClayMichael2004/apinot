#!/usr/bin/env bash
# apinot Zero-Sudo, Zero-Clone Installer
# Installs verified static binary into ~/.local/bin/apinot (no sudo required).

set -euo pipefail

INSTALL_DIR="${APINOT_INSTALL_DIR:-${HOME}/.local/bin}"
mkdir -p "${INSTALL_DIR}"

REPO="${APINOT_REPO:-ClayMichael2004/apinot}"
VERSION="${APINOT_VERSION:-}"
if [ -n "${VERSION}" ]; then
    case "${VERSION}" in
        v*) ;;
        *) VERSION="v${VERSION}" ;;
    esac
    BASE_URL="${APINOT_BASE_URL:-https://github.com/${REPO}/releases/download/${VERSION}}"
else
    BASE_URL="${APINOT_BASE_URL:-https://github.com/${REPO}/releases/latest/download}"
fi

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

# Optional explicit local binary copy (only when user sets APINOT_LOCAL_BIN=1)
if [ "${APINOT_LOCAL_BIN:-0}" = "1" ] && [ -f "./bin/${BIN_NAME}" ]; then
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

if ! command -v curl >/dev/null 2>&1; then
    echo "Error: curl is required to install apinot." >&2
    exit 1
fi

verify_sha256() {
    local archive_file="$1"
    local checksums_file="$2"
    local expected actual

    expected="$(tr -d '\r' < "${checksums_file}" | awk -v f="${ARCHIVE}" '$2 == f {print $1; exit}')"
    if [ -z "${expected}" ]; then
        echo "Error: checksum for ${ARCHIVE} not found in checksums.txt" >&2
        return 1
    fi

    if command -v sha256sum >/dev/null 2>&1; then
        actual="$(sha256sum "${archive_file}" | awk '{print $1}')"
    elif command -v shasum >/dev/null 2>&1; then
        actual="$(shasum -a 256 "${archive_file}" | awk '{print $1}')"
    else
        echo "Error: sha256sum or shasum is required to verify binary integrity (set APINOT_SKIP_CHECKSUM=1 to bypass)." >&2
        return 1
    fi

    if [ "${actual}" != "${expected}" ]; then
        echo "Error: SHA-256 mismatch for ${ARCHIVE} (expected ${expected}, got ${actual})" >&2
        return 1
    fi
    echo "Verified SHA-256 checksum for ${ARCHIVE}"
    return 0
}

if curl -fsSL "${ARCHIVE_URL}" -o "${TMP_DIR}/${ARCHIVE}" 2>/dev/null; then
    if [ "${APINOT_SKIP_CHECKSUM:-0}" != "1" ]; then
        if ! curl -fsSL "${CHECKSUMS_URL}" -o "${TMP_DIR}/checksums.txt" 2>/dev/null; then
            echo "Error: failed to download ${CHECKSUMS_URL} (set APINOT_SKIP_CHECKSUM=1 only if verifying offline)." >&2
            exit 1
        fi
        verify_sha256 "${TMP_DIR}/${ARCHIVE}" "${TMP_DIR}/checksums.txt"
    else
        echo "Warning: skipping SHA-256 verification because APINOT_SKIP_CHECKSUM=1" >&2
    fi

    if [ "${OS}" = "windows" ]; then
        if command -v unzip >/dev/null 2>&1; then
            unzip -oq "${TMP_DIR}/${ARCHIVE}" -d "${TMP_DIR}"
        elif command -v powershell.exe >/dev/null 2>&1; then
            if command -v cygpath >/dev/null 2>&1; then
                WIN_ARCHIVE="$(cygpath -w "${TMP_DIR}/${ARCHIVE}")"
                WIN_DEST="$(cygpath -w "${TMP_DIR}")"
            else
                WIN_ARCHIVE="${TMP_DIR}/${ARCHIVE}"
                WIN_DEST="${TMP_DIR}"
            fi
            APINOT_WIN_ARCHIVE="${WIN_ARCHIVE}" APINOT_WIN_DEST="${WIN_DEST}" \
                powershell.exe -NoProfile -Command 'Expand-Archive -LiteralPath $env:APINOT_WIN_ARCHIVE -DestinationPath $env:APINOT_WIN_DEST -Force'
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
elif [ "${APINOT_SOURCE_FALLBACK:-1}" = "1" ] && command -v go >/dev/null 2>&1; then
    REF="refs/heads/main"
    BUILD_VER="main"
    if [ -n "${VERSION}" ]; then
        REF="refs/tags/${VERSION}"
        BUILD_VER="${VERSION#v}"
    fi
    echo "Prebuilt release not found; building from source archive (${REF})..."
    curl -fsSL "https://github.com/${REPO}/archive/${REF}.tar.gz" -o "${TMP_DIR}/src.tar.gz"
    tar -xzf "${TMP_DIR}/src.tar.gz" -C "${TMP_DIR}"
    SRC_DIR="$(find "${TMP_DIR}" -mindepth 1 -maxdepth 1 -type d | head -n 1)"
    (cd "${SRC_DIR}" && CGO_ENABLED=0 GOOS="${OS}" GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w -X main.version=${BUILD_VER}" -o "${TARGET}.new" ./cmd/apinot)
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
    echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
fi

echo "Done. Run '${BIN_NAME} --help' to get started."
