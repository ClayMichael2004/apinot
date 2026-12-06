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
    *)
        echo "Error: unsupported architecture ${RAW_ARCH}" >&2
        echo "Supported: linux/darwin/windows on amd64/arm64 (or build with: go install github.com/${REPO}/cmd/apinot@latest)" >&2
        exit 1
        ;;
esac

case "${RAW_OS}" in
    linux)
        OS="linux"
        BIN_NAME="apinot"
        ;;
    darwin)
        OS="darwin"
        BIN_NAME="apinot"
        # Detect Apple Silicon running under Rosetta 2 translation
        if [ "${ARCH}" = "amd64" ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = "1" ]; then
            ARCH="arm64"
        fi
        ;;
    mingw*|msys*|cygwin*)
        OS="windows"
        BIN_NAME="apinot.exe"
        ;;
    *)
        echo "Error: unsupported OS ${RAW_OS}" >&2
        echo "Supported: linux/darwin/windows on amd64/arm64 (or build with: go install github.com/${REPO}/cmd/apinot@latest)" >&2
        exit 1
        ;;
esac

if [ "${OS}" = "windows" ]; then
    ARCHIVE="apinot_windows_${ARCH}.zip"
else
    ARCHIVE="apinot_${OS}_${ARCH}.tar.gz"
fi

TARGET="${INSTALL_DIR}/${BIN_NAME}"
echo "apinot CLI Installer -> ${TARGET}"

install_binary() {
    local src_path="$1"

    cp "${src_path}" "${TARGET}.new"
    chmod +x "${TARGET}.new"

    if [ "${OS}" = "windows" ]; then
        rm -f "${TARGET}.old" 2>/dev/null || true
    fi

    if mv -f "${TARGET}.new" "${TARGET}" 2>/dev/null; then
        return 0
    fi

    if [ "${OS}" = "windows" ] && [ -f "${TARGET}" ]; then
        if mv -f "${TARGET}" "${TARGET}.old" 2>/dev/null && mv -f "${TARGET}.new" "${TARGET}" 2>/dev/null; then
            rm -f "${TARGET}.old" 2>/dev/null || true
            return 0
        fi
        rm -f "${TARGET}.new" 2>/dev/null || true
        echo "Error: could not replace ${TARGET}. If apinot is currently running (e.g. 'apinot watch' or 'apinot ui'), stop it and retry." >&2
        exit 1
    fi

    rm -f "${TARGET}.new" 2>/dev/null || true
    echo "Error: failed to install binary to ${TARGET}" >&2
    exit 1
}

UPDATED_PROFILES=""
WIN_PATH_UPDATED=0
WIN_INSTALL_DIR=""

add_line_to_rc_file() {
    local rc_file="$1"
    local line="$2"
    local match_alt="$3"
    local rc_dir

    if [ -f "${rc_file}" ]; then
        if grep -Fq "${INSTALL_DIR}" "${rc_file}" 2>/dev/null || grep -Fq "${match_alt}" "${rc_file}" 2>/dev/null; then
            return 0
        fi
    fi

    rc_dir="$(dirname "${rc_file}")"
    mkdir -p "${rc_dir}" 2>/dev/null || return 1

    if [ -e "${rc_file}" ]; then
        [ -w "${rc_file}" ] || return 1
    else
        [ -w "${rc_dir}" ] || return 1
    fi

    printf '\n# Added by apinot installer\n%s\n' "${line}" >> "${rc_file}"
    if [ -z "${UPDATED_PROFILES}" ]; then
        UPDATED_PROFILES="${rc_file}"
    else
        UPDATED_PROFILES="${UPDATED_PROFILES}, ${rc_file}"
    fi
    return 0
}

add_windows_user_path() {
    local install_dir="$1"
    local win_dir status

    if ! command -v powershell.exe >/dev/null 2>&1; then
        return 0
    fi

    if command -v cygpath >/dev/null 2>&1; then
        win_dir="$(cygpath -w "${install_dir}")"
    else
        win_dir="${install_dir}"
    fi
    WIN_INSTALL_DIR="${win_dir}"

    status="$(APINOT_WIN_INSTALL_DIR="${win_dir}" powershell.exe -NoProfile -NonInteractive -Command '
        $target = ($env:APINOT_WIN_INSTALL_DIR).Trim().TrimEnd("\")
        $current = [Environment]::GetEnvironmentVariable("Path", "User")
        $entries = @()
        if ($current) {
            $entries = $current -split ";" | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne "" }
        }
        foreach ($entry in $entries) {
            if ($entry.TrimEnd("\") -ieq $target) {
                Write-Output "ALREADY_PRESENT"
                exit 0
            }
        }
        $newEntries = $entries + $target
        [Environment]::SetEnvironmentVariable("Path", ($newEntries -join ";"), "User")
        Write-Output "UPDATED"
    ' 2>/dev/null | tr -d '\r' | tail -n 1 || true)"

    if [ "${status}" = "UPDATED" ]; then
        WIN_PATH_UPDATED=1
    fi
}

configure_path() {
    local export_line fish_line match_alt in_current_path user_shell

    if [ "${INSTALL_DIR}" = "${HOME}/.local/bin" ]; then
        export_line='export PATH="$HOME/.local/bin:$PATH"'
        fish_line='fish_add_path "$HOME/.local/bin"'
        match_alt='$HOME/.local/bin'
    else
        export_line="export PATH=\"${INSTALL_DIR}:\$PATH\""
        fish_line="fish_add_path \"${INSTALL_DIR}\""
        match_alt="${INSTALL_DIR}"
    fi

    if [ -n "${GITHUB_PATH:-}" ] && [ -w "${GITHUB_PATH}" ]; then
        if ! grep -Fqx "${INSTALL_DIR}" "${GITHUB_PATH}" 2>/dev/null; then
            printf '%s\n' "${INSTALL_DIR}" >> "${GITHUB_PATH}"
        fi
    fi

    in_current_path=0
    if [[ ":${PATH}:" == *":${INSTALL_DIR}:"* ]]; then
        in_current_path=1
    fi

    user_shell="$(basename "${SHELL:-}")"

    if [ "${APINOT_NO_MODIFY_PATH:-0}" != "1" ]; then
        case "${OS}" in
            windows)
                if [ "${in_current_path}" -eq 0 ]; then
                    add_line_to_rc_file "${HOME}/.bashrc" "${export_line}" "${match_alt}" || true
                    add_line_to_rc_file "${HOME}/.bash_profile" "${export_line}" "${match_alt}" || true
                fi
                add_windows_user_path "${INSTALL_DIR}"
                ;;
            darwin)
                if [ "${in_current_path}" -eq 0 ]; then
                    case "${user_shell}" in
                        zsh)
                            add_line_to_rc_file "${HOME}/.zshrc" "${export_line}" "${match_alt}" || true
                            ;;
                        bash)
                            add_line_to_rc_file "${HOME}/.bash_profile" "${export_line}" "${match_alt}" || true
                            if [ -f "${HOME}/.bashrc" ]; then
                                add_line_to_rc_file "${HOME}/.bashrc" "${export_line}" "${match_alt}" || true
                            fi
                            ;;
                        fish)
                            add_line_to_rc_file "${HOME}/.config/fish/config.fish" "${fish_line}" "${match_alt}" || true
                            ;;
                        *)
                            if [ -f "${HOME}/.zshrc" ]; then
                                add_line_to_rc_file "${HOME}/.zshrc" "${export_line}" "${match_alt}" || true
                            else
                                add_line_to_rc_file "${HOME}/.profile" "${export_line}" "${match_alt}" || true
                            fi
                            ;;
                    esac
                fi
                ;;
            linux)
                if [ "${in_current_path}" -eq 0 ]; then
                    case "${user_shell}" in
                        zsh)
                            add_line_to_rc_file "${HOME}/.zshrc" "${export_line}" "${match_alt}" || true
                            ;;
                        fish)
                            add_line_to_rc_file "${HOME}/.config/fish/config.fish" "${fish_line}" "${match_alt}" || true
                            ;;
                        bash)
                            add_line_to_rc_file "${HOME}/.bashrc" "${export_line}" "${match_alt}" || true
                            if [ -f "${HOME}/.bash_profile" ]; then
                                if ! grep -Fq ".bashrc" "${HOME}/.bash_profile" 2>/dev/null; then
                                    add_line_to_rc_file "${HOME}/.bash_profile" "${export_line}" "${match_alt}" || true
                                fi
                            fi
                            ;;
                        *)
                            add_line_to_rc_file "${HOME}/.profile" "${export_line}" "${match_alt}" || true
                            ;;
                    esac
                fi
                ;;
        esac
    fi

    if [ "${in_current_path}" -eq 1 ]; then
        if [ "${WIN_PATH_UPDATED}" -eq 1 ]; then
            echo "Added ${WIN_INSTALL_DIR} to your Windows User PATH."
        fi
        echo "Done. Run 'apinot --help' to get started."
    elif [ -n "${UPDATED_PROFILES}" ] || [ "${WIN_PATH_UPDATED}" -eq 1 ]; then
        echo ""
        if [ -n "${UPDATED_PROFILES}" ]; then
            echo "Added ${INSTALL_DIR} to PATH in: ${UPDATED_PROFILES}"
        fi
        if [ "${WIN_PATH_UPDATED}" -eq 1 ]; then
            echo "Added ${WIN_INSTALL_DIR} to your Windows User PATH (for PowerShell, CMD, and new terminals)."
        fi
        echo "To use apinot in this terminal right now, run:"
        if [ "${user_shell}" = "fish" ]; then
            echo "  set -gx PATH \"${INSTALL_DIR}\" \$PATH"
        else
            echo "  ${export_line}"
        fi
        echo "(Or open a new terminal window and run 'apinot --help'.)"
    else
        echo ""
        echo "Note: ${INSTALL_DIR} is not in your PATH."
        echo "Run this to add it for your shell:"
        if [ "${user_shell}" = "fish" ]; then
            echo "  ${fish_line}"
        else
            echo "  ${export_line}"
        fi
        echo "Then run 'apinot --help' to get started."
    fi
}

# Optional explicit local binary copy (only when user sets APINOT_LOCAL_BIN=1)
if [ "${APINOT_LOCAL_BIN:-0}" = "1" ] && [ -f "./bin/${BIN_NAME}" ]; then
    install_binary "./bin/${BIN_NAME}"
    echo "Installed local build to ${TARGET}"
    configure_path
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
    local expected actual win_archive

    expected="$(tr -d '\r' < "${checksums_file}" | awk -v f="${ARCHIVE}" '$2 == f {print $1; exit}' | tr '[:upper:]' '[:lower:]')"
    if [ -z "${expected}" ]; then
        echo "Error: checksum for ${ARCHIVE} not found in checksums.txt" >&2
        return 1
    fi

    if command -v sha256sum >/dev/null 2>&1; then
        actual="$(sha256sum "${archive_file}" | awk '{print $1}')"
    elif command -v shasum >/dev/null 2>&1; then
        actual="$(shasum -a 256 "${archive_file}" | awk '{print $1}')"
    elif command -v openssl >/dev/null 2>&1; then
        actual="$(openssl dgst -sha256 "${archive_file}" | awk '{print $NF}')"
    elif [ "${OS}" = "windows" ] && command -v powershell.exe >/dev/null 2>&1; then
        if command -v cygpath >/dev/null 2>&1; then
            win_archive="$(cygpath -w "${archive_file}")"
        else
            win_archive="${archive_file}"
        fi
        actual="$(APINOT_WIN_FILE="${win_archive}" powershell.exe -NoProfile -NonInteractive -Command '(Get-FileHash -LiteralPath $env:APINOT_WIN_FILE -Algorithm SHA256).Hash' | tr -d '\r\n')"
    else
        echo "Error: sha256sum, shasum, or openssl is required to verify binary integrity (set APINOT_SKIP_CHECKSUM=1 to bypass)." >&2
        return 1
    fi

    actual="$(printf '%s' "${actual}" | tr '[:upper:]' '[:lower:]')"

    if [ "${actual}" != "${expected}" ]; then
        echo "Error: SHA-256 mismatch for ${ARCHIVE} (expected ${expected}, got ${actual})" >&2
        return 1
    fi
    echo "Verified SHA-256 checksum for ${ARCHIVE}"
    return 0
}

if curl -fsSL "${ARCHIVE_URL}" -o "${TMP_DIR}/${ARCHIVE}" 2>"${TMP_DIR}/curl.err"; then
    if [ "${APINOT_SKIP_CHECKSUM:-0}" != "1" ]; then
        if ! curl -fsSL "${CHECKSUMS_URL}" -o "${TMP_DIR}/checksums.txt" 2>"${TMP_DIR}/checksums.err"; then
            echo "Error: failed to download ${CHECKSUMS_URL} (set APINOT_SKIP_CHECKSUM=1 only if verifying offline)." >&2
            if [ -s "${TMP_DIR}/checksums.err" ]; then
                cat "${TMP_DIR}/checksums.err" >&2
            fi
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
                powershell.exe -NoProfile -NonInteractive -Command 'Expand-Archive -LiteralPath $env:APINOT_WIN_ARCHIVE -DestinationPath $env:APINOT_WIN_DEST -Force'
        else
            echo "Error: unzip or PowerShell is required to extract ${ARCHIVE}." >&2
            exit 1
        fi
    else
        if ! command -v tar >/dev/null 2>&1; then
            echo "Error: tar is required to extract ${ARCHIVE}." >&2
            exit 1
        fi
        tar -xzf "${TMP_DIR}/${ARCHIVE}" -C "${TMP_DIR}"
    fi

    install_binary "${TMP_DIR}/${BIN_NAME}"
    echo "Installed prebuilt ${BIN_NAME} binary to ${TARGET}"
elif [ "${APINOT_SOURCE_FALLBACK:-1}" = "1" ] && command -v go >/dev/null 2>&1; then
    if ! command -v tar >/dev/null 2>&1; then
        echo "Error: tar is required to extract source archive." >&2
        exit 1
    fi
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
    (cd "${SRC_DIR}" && CGO_ENABLED=0 GOOS="${OS}" GOARCH="${ARCH}" go build -tags webui -trimpath -ldflags="-s -w -X main.version=${BUILD_VER}" -o "${TMP_DIR}/${BIN_NAME}" ./cmd/apinot)
    install_binary "${TMP_DIR}/${BIN_NAME}"
    echo "Built and installed ${BIN_NAME} to ${TARGET}"
else
    echo "Error: no prebuilt release binary available at ${ARCHIVE_URL} and Go is not installed." >&2
    if [ -s "${TMP_DIR}/curl.err" ]; then
        cat "${TMP_DIR}/curl.err" >&2
    fi
    exit 1
fi

configure_path
