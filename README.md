# APIPulse

> **Local-First API Balance Monitor, Health Watchdog & Plain-English Error Translator**  
> Built for solo developers, startups, and engineering teams running prepaid African and global developer APIs.

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.26-00ADD8?style=flat&logo=go)](go.mod)
[![Platform](https://img.shields.io/badge/platform-linux%20%7C%20macos%20%7C%20windows-lightgrey)](https://github.com/ClayMichael2004/c1Ay)

---

## What APIPulse Does

1. **Monitors live prepaid balances (`BALANCE`)** across **Africa's Talking**, **Mobile Sasa**, **Paystack**, **Flutterwave**, **Termii**, **Twilio**, and **Brevo** — evaluating every active currency wallet cleanly and outputting both human-readable tables and structured `balances[]` JSON.
2. **Runs transparent credential & reachability probes (`PROBE`)** across **M-Pesa Daraja** (OAuth + sandbox/production validation), **OpenAI** (`GET /v1/models` + rate-limit headers), and **Wasiliana** (`UNVERIFIED` TLS gateway reachability + key format check) without fabricating balance numbers.
3. **Explains cryptic provider errors offline (`apipulse explain`)** across **M-Pesa Daraja**, **Africa's Talking**, **Wasiliana**, **Paystack**, **Twilio**, **OpenAI**, **Gemini**, **Resend**, and **Gmail SMTP**.
4. **Alerts on low balances and recovers cleanly (`apipulse watch`)** with desktop notifications (auto-disabled in headless CI/Linux containers), multi-channel webhooks (Discord, Slack, custom JSON), and atomic persistent state (`state.json`) for `--once` cron jobs.

---

## Installation (No Git Clone, No Sudo Required)

```bash
curl -fsSL https://raw.githubusercontent.com/ClayMichael2004/c1Ay/main/install.sh | bash
```

Installs the static binary into `~/.local/bin/apipulse` (verifying SHA-256 checksums on release archives).

Or run via minimal distroless Docker image:
```bash
docker build -t apipulse:v1 .
docker run --rm --env-file .env apipulse:v1 check --no-dotenv
```

---

## Quickstart

```bash
# 1. Scaffold project config from .env
apipulse init

# 2. Check all detected providers concurrently
apipulse check

# 3. Inspect config & detected keys without making network calls
apipulse check --dry-run

# 4. Run a strict CI/CD gate (exits 1 on broken keys or 0 detected providers; 2 on soft WARN unless --fail-on=critical)
apipulse check --strict --no-dotenv --fail-on=critical

# 5. Configure persistent multi-channel webhooks & custom thresholds
apipulse config set webhook discord "https://discord.com/api/webhooks/ID/TOKEN"
apipulse config set threshold at 2500

# 6. Run continuous watchdog or single-tick cron check with persisted cooldown/recovery state
apipulse watch --interval 15m
apipulse watch --once --no-dotenv --state-file .apipulse-state.json

# 7. Translate cryptic errors offline (argument or piped log file)
apipulse explain "ResultCode: 1037"
cat app.log | apipulse explain
```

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

## Local Documentation Web UI

The minimal core `apipulse` binary keeps dependencies small and secret-auditable. To launch the local interactive documentation site:

```bash
# Dedicated standalone web binary
go run ./cmd/web

# Or build CLI with embedded web UI
go build -tags webui -o bin/apipulse ./cmd/apipulse && ./bin/apipulse ui -p 8080
```

---

## Documentation & Security

- [Security Policy & Threat Model](SECURITY.md)
- [Sample Project Configuration](.apipulse.example.yaml)
- [Comprehensive Technical Specification](docs/TECHNICAL_SPECIFICATION.md)
- [Truth-Seeking Feasibility & Viability Report](docs/FEASIBILITY_AND_VIABILITY_REPORT.md)
- [Parked V2 Organizations Blueprint](v2.md)

## License

This project is licensed under the [MIT License](LICENSE).
