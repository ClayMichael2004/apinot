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

## Shell autocompletion

`apinot` includes built-in completion generators for `bash`, `zsh`, `fish`, and `powershell`. Run `apinot completion --help` or `apinot completion <shell> --help` to see the exact flags; each shell also accepts `--no-descriptions` to disable completion descriptions.

### bash

```bash
# Current shell session
source <(apinot completion bash)

# Every new session (Linux)
apinot completion bash > /etc/bash_completion.d/apinot

# Every new session (macOS)
apinot completion bash > $(brew --prefix)/etc/bash_completion.d/apinot
```

This script depends on the `bash-completion` package. Start a new shell for persistent setup to take effect.

### zsh

```bash
# Enable completion once if it is not already enabled
echo "autoload -U compinit; compinit" >> ~/.zshrc

# Current shell session
source <(apinot completion zsh)

# Every new session (Linux)
apinot completion zsh > "${fpath[1]}/_apinot"

# Every new session (macOS)
apinot completion zsh > $(brew --prefix)/share/zsh/site-functions/_apinot
```

### fish

```bash
# Current shell session
apinot completion fish | source

# Every new session
apinot completion fish > ~/.config/fish/completions/apinot.fish
```

### PowerShell

```powershell
# Current shell session
apinot completion powershell | Out-String | Invoke-Expression

# Every new session: add the output of the command above to your PowerShell profile
```

Start a new shell after installing completions for persistent sessions.

## Docker

The repository ships a `Dockerfile` that compiles a static binary (`CGO_ENABLED=0`, `-trimpath`) into a distroless `nonroot` image, so the container needs no shell and runs unprivileged.

Build the CLI-only image, which is the default:

```bash
docker build -t apinot:dev .
docker run --rm --env-file .env apinot:dev check --no-dotenv
```

Build the image with the offline Web UI embedded, for `apinot ui --local` inside the container:

```bash
docker build --build-arg BUILD_TAGS=webui -t apinot:dev-webui .
docker run --rm -p 8080:8080 --env-file .env apinot:dev-webui ui --local --host 0.0.0.0 --port 8080
```

Two build arguments decide what the image reports and contains:

| Build argument | Effect | Default |
| --- | --- | --- |
| `VERSION` | Value `apinot version` prints, without the leading `v`. | `0.1.3-dev` |
| `BUILD_TAGS` | Empty builds the CLI only; `webui` embeds the offline Web UI. | empty (CLI only) |

The default `VERSION` is a `-dev` string on purpose: an image built from `main` is not a release, so it should not report a release tag. For a release image, pass the tag yourself:

```bash
TAG=v0.1.3
docker build --build-arg VERSION="${TAG#v}" -t "apinot:${TAG#v}" .
```
