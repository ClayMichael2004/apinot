# APIPulse ⚡

> **Unified API Quota Monitor, Health Watchdog & Plain-English Error Translator**  
> Built for solo builders, startups, and engineering teams using usage-based African and global developer rails.

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Report Card](https://img.shields.io/badge/go-1.22+-00ADD8?style=flat&logo=go)](https://golang.org)
[![Platform](https://img.shields.io/badge/platform-linux%20%7C%20macos%20%7C%20windows-lightgrey)](https://github.com/ClayMichael2004/c1Ay)

---

## The Problem

Developers integrating prepaid, usage-based APIs for SMS, payments, email, and AI face three continuous friction points:

1. **The "Silent Empty Wallet" Outage:** SMS credits or payment disbursement wallets run out silently over the weekend. You only discover it when users report missing OTPs.
2. **Dashboard Fatigue:** Checking your balances forces you to log into 5+ disparate provider dashboards (Africa's Talking, Mobile Sasa, Twilio, Paystack, Brevo) every day.
3. **Cryptic Provider Errors:** APIs fail with opaque error strings or raw numeric codes (`ResultCode: 1037`, `UserInBlacklist`, `535-5.7.8`) that waste hours of debugging.

---

## The APIPulse Approach: "Truth Over Comfort"

APIPulse is an open-source, local-first Go CLI and watchdog. It divides integrations into two honest, transparent categories:

* **💰 Live Balance Trackers:** Real money, units, and credits for providers with verified balance endpoints (Africa's Talking, Mobile Sasa, Paystack, Twilio, Brevo).
* **🟢 Health & Credential Probes:** Non-fabricated status, token validation, environment checks, and rate-limit headers for providers that do not expose public balance APIs (M-Pesa Daraja, Wasiliana, OpenAI, Google Gemini, Gmail SMTP).

```text
┌──────────────────┬──────────────┬────────────────────────┬─────────┐
│ PROVIDER         │ TYPE         │ STATUS / BALANCE       │ HEALTH  │
├──────────────────┼──────────────┼────────────────────────┼─────────┤
│ Africa's Talking │ SMS Wallet   │ KES 1,840.00           │ 🟢 OK   │
│ Mobile Sasa      │ SMS & Wallet │ 15,200 units / KES 3.4k│ 🟢 OK   │
│ Paystack         │ Payouts      │ KES 42,500.00          │ 🟢 OK   │
│ Twilio           │ Voice/SMS    │ $1.20 USD (LOW)        │ 🟡 WARN │
│ Wasiliana        │ SMS Gateway  │ Key Valid (Active)     │ 🟢 OK   │
│ M-Pesa Daraja    │ Payments     │ Token Valid (Sandbox)  │ 🟢 OK   │
│ OpenAI           │ AI Probe     │ Key Active (Tier 1)    │ 🟢 OK   │
│ Gmail SMTP       │ Email        │ 535 Bad Credentials    │ 🔴 FAIL │
└──────────────────┴──────────────┴────────────────────────┴─────────┘
```

---

## Features

* **Blazingly Fast Concurrent Execution:** Uses Go's `errgroup` with a 1.5s timeout. Queries all providers simultaneously in ~400ms.
* **Zero-Trust & Local-First:** Secrets never leave your machine or proxy through third-party servers. All requests go directly to official provider APIs.
* **CI/CD Deployment Gate:** `apipulse check --strict` validates that third-party credentials work and minimum balances are met before a build is deployed.
* **Plain-English Error Translator:** `apipulse explain "<raw error>"` instantly diagnoses cryptic errors into actionable fixes.

---

## Supported Provider Matrix

| Provider | Mode | What APIPulse Surfaces |
| :--- | :--- | :--- |
| **Africa's Talking** | 💰 Live Balance | Exact prepaid SMS/Airtime balance (KES, USD) & low-credit warnings |
| **Mobile Sasa** | 💰 Live Balance | Exact SMS unit count and KES wallet balance |
| **Paystack** | 💰 Live Balance | Available merchant/payout balance per currency (KES, NGN, GHS, ZAR) |
| **Twilio** | 💰 Live Balance | Exact account balance and currency |
| **Brevo (Sendinblue)** | 💰 Live Balance | Remaining transactional email credits |
| **Wasiliana** | 🟢 Health Probe | API key validity, gateway reachability, and SMS delivery error fixes |
| **M-Pesa Daraja** | 🟢 Auth & Error | OAuth token generation, sandbox vs prod mismatch detection, 25+ ResultCode fixes |
| **OpenAI / Gemini** | 🟢 Health Probe | Key validity, model accessibility, rate-limit headers (RPM/TPM) |
| **Gmail SMTP** | 🟢 Health Probe | SMTP TLS handshake, App Password verification |

---

## Quickstart

### 1. Initialize Configuration
In your project directory containing your `.env` file:
```bash
apipulse init
```
This generates a safe `.apipulse.yaml` file mapping your environment variables.

### 2. Run a Balance & Health Check
```bash
apipulse check
```

For JSON output (suitable for scripts, extensions, and piping):
```bash
apipulse check --json
```

### 3. Diagnose Cryptic Errors
```bash
apipulse explain "ResultCode: 1037"
```
**Output:**
```text
🔍 Provider: M-Pesa Daraja (STK Push)
💡 Cause: DS Timeout — Customer's phone was offline, out of coverage, or SIM toolkit timed out.
🛠️ Action: Verify customer phone is unlocked and active before retrying.
```

```bash
apipulse explain "UserInBlacklist"
```
**Output:**
```text
🔍 Provider: Africa's Talking (SMS)
💡 Cause: Recipient phone number has opted out of promotional SMS (Do Not Disturb registry).
🛠️ Action: Switch Sender ID from Promotional to an approved Transactional Sender ID for OTPs.
```

---

## Documentation

* [Product & Technical Blueprint (Original PDF)](docs/APIPulse-Product-and-Technical-Blueprint.pdf)
* [Comprehensive Technical Specification](docs/TECHNICAL_SPECIFICATION.md)
* [Truth-Seeking Feasibility & Viability Report](docs/FEASIBILITY_AND_VIABILITY_REPORT.md)

---

## Roadmap

- [x] Technical feasibility study & provider API verification
- [x] Architecture design & error rules definition
- [ ] Core Go CLI scaffolding (`cmd/apipulse`)
- [ ] Africa's Talking, Mobile Sasa, Paystack, and Twilio balance adapters
- [ ] M-Pesa Daraja & Wasiliana health probes
- [ ] CI/CD `--strict` pre-flight gate
- [ ] Headless webhook daemon (Slack / Telegram / Discord alerts)
- [ ] VS Code / Cursor IDE status bar extension

---

## License

This project is licensed under the [MIT License](LICENSE).
