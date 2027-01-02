# apinot

> **Local-First API Balance Monitor, Health Watchdog & Plain-English Error Translator**  
> Built for solo developers, startups, and engineering teams running prepaid African and global developer APIs.

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.26-00ADD8?style=flat&logo=go)](go.mod)
[![Platform](https://img.shields.io/badge/platform-linux%20%7C%20macos%20%7C%20windows-lightgrey)](https://github.com/ClayMichael2004/apinot)

---

## What apinot Does

1. **Monitors live prepaid balances (`BALANCE`)** across **Africa's Talking**, **Mobile Sasa**, **Paystack**, **Flutterwave**, **Termii**, **Twilio**, and **Brevo** — evaluating every active currency wallet (including multiple accounts via named `checks:` + `--tag` filtering) and outputting both human-readable tables and structured `balances[]` JSON.
2. **Runs transparent credential & reachability probes (`PROBE`)** across **M-Pesa Daraja** (OAuth + sandbox/production validation), **OpenAI** (`GET /v1/models` + rate-limit headers), **Google Gemini** (`GET /v1beta/models`, read-only), **Resend** (`GET /domains` key health probe), and **Wasiliana** (`UNVERIFIED` TLS gateway reachability + key format check) without fabricating balance numbers.
3. **Explains cryptic provider errors automatically & offline (`apinot explain`)** across **M-Pesa Daraja**, **Africa's Talking**, **Wasiliana**, **Paystack**, **Twilio**, **OpenAI**, **Gemini**, **Resend**, and **Gmail SMTP**, and auto-attaches remediation hints (`suggestion`) when live checks fail.
4. **Alerts reliably with retry & recovery (`apinot watch`)** with desktop notifications (auto-disabled in headless CI/Linux containers), 3-attempt webhook retries, failure-safe cooldowns (preserves state if all channels fail), and atomic persistent `state.json` for `--once` cron jobs.

---

## Installation (No Git Clone, No Sudo Required)

```bash
curl -fsSL https://raw.githubusercontent.com/ClayMichael2004/apinot/main/install.sh | bash
```

Installs the static binary into `~/.local/bin/apinot` (verifying SHA-256 checksums on release archives).

Or run via minimal distroless Docker image:
```bash
docker build -t apinot:v1 .
docker run --rm --env-file .env apinot:v1 check --no-dotenv
```

Add `--build-arg BUILD_TAGS=webui` to that build when you want the offline Web UI in the image. See [docs/INSTALL.md](docs/INSTALL.md#docker) for both flavours and the `VERSION` build argument.

### Installer options

`install.sh` reads these environment variables; the defaults below match the script:

| Variable | Effect | Default |
| --- | --- | --- |
| `APINOT_INSTALL_DIR` | Directory the binary is written to | `$HOME/.local/bin` |
| `APINOT_VERSION` | Release tag to install; a leading `v` is added when missing | latest release |
| `APINOT_LOCAL_BIN=1` | Install the binary you built at `./bin/apinot` (`./bin/apinot.exe` on Windows) in the current directory instead of downloading a release | unset (download) |
| `APINOT_SKIP_CHECKSUM=1` | Skip SHA-256 verification of the release archive | unset (verify) |

```bash
export APINOT_VERSION=v0.1.3
curl -fsSL https://raw.githubusercontent.com/ClayMichael2004/apinot/main/install.sh | bash

curl -fsSL https://raw.githubusercontent.com/ClayMichael2004/apinot/main/install.sh | APINOT_INSTALL_DIR="$HOME/bin" bash
```

**Security:** `APINOT_SKIP_CHECKSUM=1` turns off checksum verification. Use it only when `checksums.txt` cannot be downloaded, never on untrusted networks.

See [docs/INSTALL.md](docs/INSTALL.md) for the full installer reference.

---

## Quickstart

```bash
# 1. Scaffold project config from .env
apinot init

# 2. Check all detected providers concurrently
apinot check

# 3. Inspect config & detected keys without making network calls
apinot check --dry-run

# 4. Run a strict CI/CD gate (exits 1 on broken keys or 0 detected providers; 2 on soft WARN unless --fail-on=critical)
apinot check --strict --no-dotenv --fail-on=critical

# 5. Configure persistent multi-channel webhooks & custom thresholds
apinot config set webhook discord "https://discord.com/api/webhooks/ID/TOKEN"
apinot config set threshold at 2500

# 6. Run continuous watchdog or single-tick cron check with persisted cooldown/recovery state
apinot watch --interval 15m
apinot watch --once --no-dotenv --state-file .apinot-state.json

# 7. Translate cryptic errors offline (argument or piped log file)
apinot explain "ResultCode: 1037"
cat app.log | apinot explain
apinot explain --json "ResultCode: 1037"   # machine-readable JSON for scripts and CI error handlers
```

---

## Shell Autocompletion

`apinot` ships with a built-in `apinot completion` command for `bash`, `zsh`, `fish`, and `powershell`. Run `apinot completion --help` (or `apinot completion <shell> --help`) to inspect the exact flags; each shell also accepts `--no-descriptions` to turn off completion descriptions.

### bash

```bash
# Load completions in your current shell session
source <(apinot completion bash)

# Load completions for every new session (Linux)
apinot completion bash > /etc/bash_completion.d/apinot

# Load completions for every new session (macOS)
apinot completion bash > $(brew --prefix)/etc/bash_completion.d/apinot
```

This script depends on the `bash-completion` package. Start a new shell after installing it for the first time.

### zsh

```bash
# Enable shell completion once if it is not already enabled
echo "autoload -U compinit; compinit" >> ~/.zshrc

# Load completions in your current shell session
source <(apinot completion zsh)

# Load completions for every new session (Linux)
apinot completion zsh > "${fpath[1]}/_apinot"

# Load completions for every new session (macOS)
apinot completion zsh > $(brew --prefix)/share/zsh/site-functions/_apinot
```

### fish

```bash
# Load completions in your current shell session
apinot completion fish | source

# Load completions for every new session
apinot completion fish > ~/.config/fish/completions/apinot.fish
```

### PowerShell

```powershell
# Load completions in your current shell session
apinot completion powershell | Out-String | Invoke-Expression

# Load completions for every new session: add the output of the command above to your PowerShell profile
```

Start a new shell after installing completions for persistent sessions.

---

## CI/CD Exit Codes & Copy-Paste Recipes

Under `--strict` or `--fail-on`:
- `0`: All evaluated providers are healthy (or `WARN` only when `--fail-on=critical` is set so urgent hotfixes aren't blocked by soft balance warnings).
- `1`: At least one provider failed `CRITICAL`, config/YAML validation failed, or `0` providers were evaluated under gate mode (preventing silent missing-secret passes).
- `2`: At least one provider reported `WARN` (when `--fail-on=warn` or `--strict` without `--fail-on=critical`).

Ready-to-use GitHub Actions workflows live in:
- [`examples/github-actions/deploy-gate.yml`](examples/github-actions/deploy-gate.yml)
- [`examples/github-actions/watchdog-cron.yml`](examples/github-actions/watchdog-cron.yml)

---

## Web UI & Documentation

Open the hosted web UI and documentation in your default browser:

```bash
# Open https://apinot-kdpo.onrender.com/ in your default browser
apinot ui

# Print the URL without launching a browser
apinot ui --no-open
```

Official `apinot` releases also include the embedded offline documentation server via `--local`:

```bash
# Launch offline local server from an official release binary (or `-tags webui` source build)
apinot ui --local -p 8080

# Or build from source with embedded web UI
go build -tags webui -o bin/apinot ./cmd/apinot && ./bin/apinot ui --local -p 8080

# Or run the standalone web server
go run ./cmd/web
```

---

## Documentation & Security

- [Security Policy & Threat Model](SECURITY.md)
- [Contributing Guidelines](CONTRIBUTING.md)
- [Code of Conduct](CODE_OF_CONDUCT.md)
- [Sample Project Configuration](.apinot.example.yaml)
- [Comprehensive Technical Specification](docs/TECHNICAL_SPECIFICATION.md)
- [Truth-Seeking Feasibility & Viability Report](docs/FEASIBILITY_AND_VIABILITY_REPORT.md)

## License

This project is licensed under the [MIT License](LICENSE).
