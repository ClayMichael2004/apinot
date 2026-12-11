# Installing apinot

The zero-sudo installer downloads the release archive for your platform, verifies its SHA-256 checksum against `checksums.txt` from the same release, and writes the binary to `$HOME/.local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/ClayMichael2004/apinot/main/install.sh | bash
```

Supported platforms: linux and macOS on amd64/arm64, and Windows through Git Bash, MSYS or Cygwin, where the binary is installed as `apinot.exe`. On other platforms build from source with `go install github.com/ClayMichael2004/apinot/cmd/apinot@latest`.

## Environment variables

These are read by `install.sh` exactly as implemented in the script:

| Variable | Effect | Default |
| --- | --- | --- |
| `APINOT_INSTALL_DIR` | Directory the binary is written to. Created with `mkdir -p` if missing. | `$HOME/.local/bin` |
| `APINOT_VERSION` | Release tag to install. A leading `v` is added when missing, so `0.1.3` and `v0.1.3` are equivalent. | latest release (`releases/latest/download`) |
| `APINOT_LOCAL_BIN` | With `1`, and only when `./bin/apinot` (or `./bin/apinot.exe` on Windows) exists in the current directory, installs that binary instead of downloading a release. If the file is missing, the script falls back to a normal download. | unset (download a release) |
| `APINOT_SKIP_CHECKSUM` | With `1`, skips SHA-256 verification of the downloaded archive and prints a warning. | unset (verify) |

The installer never needs root: it installs only inside `APINOT_INSTALL_DIR`, which defaults to a path inside your home directory. `APINOT_LOCAL_BIN` does not change permissions or the install directory; use `APINOT_INSTALL_DIR` for that.

## Examples

Pin a specific release:

```bash
export APINOT_VERSION=v0.1.3
curl -fsSL https://raw.githubusercontent.com/ClayMichael2004/apinot/main/install.sh | bash
```

Install into a different directory:

```bash
curl -fsSL https://raw.githubusercontent.com/ClayMichael2004/apinot/main/install.sh | APINOT_INSTALL_DIR="$HOME/bin" bash
```

Install a binary you built yourself:

```bash
git clone https://github.com/ClayMichael2004/apinot
cd apinot
go build -o bin/apinot ./cmd/apinot    # bin/apinot.exe on Windows
APINOT_LOCAL_BIN=1 ./install.sh
```

## Checksum verification

By default the installer downloads `checksums.txt` from the same release and compares the SHA-256 of the archive before installing. If no SHA-256 tool is available (`sha256sum`, `shasum`, `openssl`, or PowerShell `Get-FileHash` on Windows), the installer exits with an error instead of installing an unverified binary.

`APINOT_SKIP_CHECKSUM=1` bypasses that verification and prints `Warning: skipping SHA-256 verification because APINOT_SKIP_CHECKSUM=1`. Use it only when the checksum file cannot be downloaded, for example in an offline sandbox where you already verified the archive another way. Do not use it on untrusted networks or in production runners.
