# apinot Technical Specification & Implementation Guide

**Document Version:** 1.1.0  
**Status:** Active Draft  
**Target Architecture:** Go Core Engine (CLI) + Headless CI/CD + Optional TypeScript IDE Wrapper  

---

## 1. System Vision & Architecture

apinot is a local-first, zero-trust developer watchdog and error translator designed for developers and startups building on usage-based third-party APIs (SMS, payments, email, and AI).

### 1.1 Architectural Philosophy: "Truth Over Comfort"
Unlike tools that guess or scrape dashboards, apinot operates on two strict, non-negotiable operational modes:
1. **Mode A (Live Balance Trackers):** Only for providers that expose a verified programmatic balance/units endpoint. Exact numbers and remaining credits are surfaced.
2. **Mode B & C (Health, Auth & Rate-Limit Probes):** For providers that do not have balance APIs (e.g. OpenAI, Resend, Wasiliana, Gmail SMTP, M-Pesa Daraja). apinot explicitly verifies credential validity, token generation, gateway reachability, and rate-limit headers without fabricating quota metrics.

### 1.2 System Topology

```mermaid
flowchart TD
    subgraph LocalDev["Developer Environment (Local-First)"]
        Config[".apinot.yaml / Safe .env Parser"]
        Engine["apinot Go Engine (Single Binary ~8MB)"]
        
        Config --> Engine
        
        subgraph Workers["Concurrent Probe Pool (errgroup / 1.5s timeout)"]
            W_AT["Africa's Talking Adapter"]
            W_MS["Mobile Sasa Adapter"]
            W_PAY["Paystack Adapter"]
            W_TW["Twilio Adapter"]
            W_BR["Brevo Adapter"]
            W_RS["Resend Adapter"]
            W_MP["Daraja OAuth Adapter"]
            W_WS["Wasiliana Probe Adapter"]
            W_AI["OpenAI / Gemini Probe Adapter"]
            W_SMTP["Gmail SMTP Probe Adapter"]
        end
        
        Engine --> Workers
    end
    
    subgraph Outputs["Surfaces & Interfaces"]
        CLI["Terminal CLI (lipgloss / pterm table)"]
        CI["CI/CD Gate (apinot check --strict, exit code 0/1)"]
        JSON["Machine-Readable stdout (--json)"]
        Explain["CLI Diagnostic Tool (apinot explain '<error>')"]
        IDE["VS Code / Cursor Status Bar (via json IPC)"]
        Hook["Headless Alerts (Slack, Telegram, Webhook)"]
    end
    
    Workers --> CLI
    Workers --> CI
    Workers --> JSON
    Workers --> Explain
    JSON --> IDE
    Workers --> Hook
```

---

## 2. Supported Provider Registry & Detailed Protocols

### 2.1 Africa's Talking (Mode A: Balance)
* **Purpose:** Monitor prepaid SMS and Airtime wallet to prevent silent OTP drop-offs.
* **Authentication:** `ApiKey` (HTTP header) + `username` (Query parameter).
* **Endpoint:** `GET https://api.africastalking.com/version1/user?username={username}`
  * *Sandbox endpoint:* `https://api.sandbox.africastalking.com/version1/user?username=sandbox`
* **Request Headers:**
  ```http
  Accept: application/json
  apiKey: <AT_API_KEY>
  ```
* **Response Schema (200 OK):**
  ```json
  {
    "UserData": {
      "balance": "KES 1450.0000"
    }
  }
  ```
* **Status Logic:**
  * Parse float from string (strip currency prefix).
  * If balance < `warning_threshold` (e.g. KES 500), status = `WARN`.
  * If balance <= 0, status = `CRITICAL`.

---

### 2.2 Mobile Sasa (Mode A: Balance)
* **Purpose:** Monitor Kenyan SMS units and primary wallet balance.
* **Authentication:** Bearer token (`mbs_...`) passed in the Authorization header.
* **Endpoint:** `GET https://api.mobilesasa.com/api/v1/units/balance`
* **Request Headers:**
  ```http
  Accept: application/json
  Authorization: Bearer <MOBILESASA_TOKEN>
  ```
* **Response Schema (200 OK):**
  ```json
  {
    "success": true,
    "data": {
      "sms_balance": 15200,
      "wallet_balance": 3450.00,
      "email_balance": 0,
      "intl_balance": 0,
      "local_account_no": "MBS1234"
    }
  }
  ```
* **Status Logic:**
  * Extract `sms_balance` (integer units) and `wallet_balance` (float KES).
  * If `sms_balance` < 200 units, status = `WARN`.

---

### 2.3 Paystack (Mode A: Balance)
* **Purpose:** Monitor merchant available balance per currency for automated payouts/transfers.
* **Authentication:** Secret Key (`sk_live_...` or `sk_test_...`) in Authorization header.
* **Endpoint:** `GET https://api.paystack.co/balance`
* **Request Headers:**
  ```http
  Authorization: Bearer <PAYSTACK_SECRET_KEY>
  ```
* **Response Schema (200 OK):**
  ```json
  {
    "status": true,
    "message": "Balances retrieved",
    "data": [
      {
        "currency": "KES",
        "balance": 4500000
      },
      {
        "currency": "NGN",
        "balance": 12000000
      }
    ]
  }
  ```
* **Note on Units:** Paystack returns balances in subunit (e.g. kobo or cents). Balance must be divided by 100 (`balance / 100.0`).

---

### 2.4 Twilio (Mode A: Balance)
* **Purpose:** Monitor prepaid voice and SMS account funds.
* **Authentication:** Basic Auth (`AccountSid` as username, `AuthToken` as password).
* **Endpoint:** `GET https://api.twilio.com/2010-04-01/Accounts/{AccountSid}/Balance.json`
* **Response Schema (200 OK):**
  ```json
  {
    "account_sid": "ACXXXXX",
    "balance": "14.50",
    "currency": "USD"
  }
  ```

---

### 2.5 Brevo / Sendinblue (Mode A: Balance)
* **Purpose:** Monitor transactional email credits.
* **Authentication:** `api-key` header.
* **Endpoint:** `GET https://api.brevo.com/v3/account`
* **Response Schema (200 OK):**
  ```json
  {
    "email": "dev@startup.co.ke",
    "plan": [
      {
        "type": "payAsYouGo",
        "credits": 4200.0
      }
    ]
  }
  ```

---

### 2.6 Wasiliana (Mode B: Health & Credential Probe)
* **Purpose:** Verify API key validity and gateway availability.
* **Authentication:** API Key (`wk_...`).
* **Technical Reality:** Wasiliana uses a single unified M-Pesa wallet across SMS, WhatsApp, and Voice. As of currently documented APIs, no public endpoint exposes raw wallet balances programmatically.
* **Probe Mechanism:** Issue an authenticated lightweight ping/status check.
* **What apinot Surfaces:**
  * `Key Valid (Active)` or `401 Unauthorized (Invalid API Key)`.
  * Comprehensive error code explanations for SMS dispatch failures.

---

### 2.7 M-Pesa Daraja (Mode C: OAuth Health & Environment Check)
* **Purpose:** Confirm credentials generate live tokens and alert on Sandbox/Production URL mismatches.
* **Authentication:** Basic Auth (`Base64(ConsumerKey:ConsumerSecret)`).
* **Endpoints:**
  * *Sandbox:* `https://sandbox.safaricom.co.ke/oauth/v1/generate?grant_type=client_credentials`
  * *Production:* `https://api.safaricom.co.ke/oauth/v1/generate?grant_type=client_credentials`
* **Response Schema (200 OK):**
  ```json
  {
    "access_token": "cGFzc3dvcmQ...",
    "expires_in": "3599"
  }
  ```
* **Heuristics & Checks:**
  * Validate token generation within 1.5 seconds.
  * Environment check: If `.env` contains `MPESA_ENV=production` but credentials only succeed on the sandbox endpoint, surface a critical warning: **"Daraja credentials only valid in Sandbox mode; Production credentials missing."**

---

### 2.8 OpenAI & Google Gemini (Mode B: Key Health & Rate-Limit Probe)
* **Endpoints:**
  * OpenAI: `GET https://api.openai.com/v1/models` (`Authorization: Bearer <KEY>`)
  * Gemini: `GET https://generativelanguage.googleapis.com/v1beta/models` (`x-goog-api-key: <KEY>`, read-only; key never placed in URL)
* **Technical Reality:** Neither provider exposes customer credit/dollar balances over basic API keys.
* **What apinot Surfaces:**
  * HTTP status (`200 OK` vs `401 Invalid Key` vs `403 Forbidden`).
  * Rate-limit headers (`x-ratelimit-remaining-requests`, `x-ratelimit-remaining-tokens`).
  * Explicit disclaimer: *"Key Active (Quota balance not exposed by OpenAI API)"*.

---

### 2.9 Gmail SMTP (Mode B: Auth & Connection Check)
* **Probe Mechanism:** Standard Go `net/smtp` package connection to `smtp.gmail.com:587` with `STARTTLS` followed by `AUTH PLAIN` and `NOOP`.
* **Technical Reality:** SMTP does not track daily email volumes (500/day free, 2000/day Workspace). apinot only verifies credential acceptance and alerts if an App Password is required.

---

## 3. Plain-English Error Translation Engine (`apinot explain`)

The error translation engine operates offline using a fast compiled regex pattern matcher.

### 3.1 Rules Catalog

```yaml
rules:
  - id: daraja_1037
    provider: "M-Pesa Daraja"
    pattern: "ResultCode[:\"\\s]+1037"
    title: "DS Timeout (Device Unreachable)"
    cause: "The customer's phone was switched off, out of network coverage, or the SIM card took too long to render the STK push prompt."
    action: "Prompt the customer to confirm their phone is unlocked and connected to Safaricom network before retrying."

  - id: daraja_2001
    provider: "M-Pesa Daraja"
    pattern: "ResultCode[:\"\\s]+2001"
    title: "Invalid PIN Entered"
    cause: "The customer entered an incorrect M-Pesa PIN on their phone."
    action: "Do not retry automatically. Inform the customer in your UI that the PIN was incorrect."

  - id: daraja_1032
    provider: "M-Pesa Daraja"
    pattern: "ResultCode[:\"\\s]+1032"
    title: "Transaction Cancelled by User"
    cause: "The customer pressed 'Cancel' on the STK push prompt."
    action: "Show a polite retry button to the user."

  - id: at_user_in_blacklist
    provider: "Africa's Talking"
    pattern: "UserInBlacklist"
    title: "Recipient on DND (Do Not Disturb) List"
    cause: "The recipient's phone number has opted out of promotional SMS with their telecom operator."
    action: "Switch your Sender ID in code from Promotional to an approved Transactional Sender ID."

  - id: at_insufficient_balance
    provider: "Africa's Talking"
    pattern: "InsufficientBalance|NotEnoughBalance"
    title: "Prepaid SMS Wallet Empty"
    cause: "Your Africa's Talking account has run out of funds."
    action: "Top up your account via the Africa's Talking dashboard or M-Pesa Paybill 525900."

  - id: gmail_smtp_535
    provider: "Gmail SMTP"
    pattern: "535[- ]5\\.7\\.8"
    title: "Google Password Authentication Blocked"
    cause: "Google blocks standard account passwords for third-party SMTP clients."
    action: "Enable 2-Step Verification on the Google account and generate a dedicated 16-character App Password."

  - id: openai_quota
    provider: "OpenAI"
    pattern: "insufficient_quota"
    title: "OpenAI Account Credits Depleted"
    cause: "You have exceeded your monthly budget or your prepaid credit balance is $0.00."
    action: "Visit platform.openai.com/account/billing and add prepaid balance."

  - id: resend_403_testing
    provider: "Resend"
    pattern: "validation_error.*testing domain restriction"
    title: "Sending from Sandbox Domain"
    cause: "You are attempting to send an email to a third-party address using 'onboarding@resend.dev'."
    action: "In test mode, Resend only allows sending to your own signup email. Verify a custom domain in Resend to send to anyone."
```

---

## 4. Configuration Schema (`.apinot.yaml`)

```yaml
version: 1

# Environment key mapping
keys:
  africas_talking:
    api_key_env: "AT_API_KEY"
    username_env: "AT_USERNAME"
    min_balance_kes: 500.0

  mobilesasa:
    token_env: "MOBILESASA_TOKEN"
    min_units: 300

  paystack:
    secret_key_env: "PAYSTACK_SECRET_KEY"
    min_balance_kes: 5000.0

  twilio:
    account_sid_env: "TWILIO_ACCOUNT_SID"
    auth_token_env: "TWILIO_AUTH_TOKEN"
    min_balance_usd: 5.0

  daraja:
    consumer_key_env: "MPESA_CONSUMER_KEY"
    consumer_secret_env: "MPESA_CONSUMER_SECRET"
    environment: "sandbox" # or "production"

  wasiliana:
    api_key_env: "WASILIANA_API_KEY"

# Alerting destinations (for headless watchdog mode)
alerts:
  webhook:
    url: "${SLACK_OR_DISCORD_WEBHOOK_URL}"
    on_warning: true
    on_critical: true
```

---

## 5. Phased Engineering Roadmap

```mermaid
gantt
    title apinot Open-Source Development Roadmap
    dateFormat  YYYY-MM-DD
    section Phase 1: Go Core & Local Balances
    Cobra CLI & Config Scanner        :2026-12-01, 4d
    Africa's Talking & Mobile Sasa    :2026-12-05, 4d
    Paystack & Twilio Adapters        :2026-12-09, 3d
    Terminal Output & --json          :2026-12-12, 3d
    section Phase 2: Diagnostics & CI/CD
    CLI Pre-Flight Gate (--strict)    :2026-12-15, 3d
    Error Explain Engine (25+ rules)  :2026-12-18, 5d
    Wasiliana & Daraja Probes         :2026-12-23, 4d
    section Phase 3: Distribution & Alerts
    Headless Webhook Daemon           :2026-12-27, 4d
    GoReleaser Cross-Platform Builds  :2026-12-31, 3d
    GitHub Launch & Documentation     :2027-01-03, 3d
    section Phase 4: IDE Extensions
    VS Code / Cursor Extension Wrapper:2027-01-06, 7d
```

### Phase 1: The Core Go Engine
* Stand up Go module (`github.com/ClayMichael2004/apinot`).
* Build `apinot init` interactive wizard.
* Implement concurrent balance fetchers using Go's `golang.org/x/sync/errgroup` with strict 1.5s context timeouts.
* Implement rich terminal table output with ANSI colors using `charmbracelet/lipgloss`.

### Phase 2: Diagnostic Rulebook & CI/CD Gate
* Implement `apinot check --strict` returning POSIX exit code `0` on healthy status and exit code `1` if any monitored service is degraded or below configured thresholds.
* Implement `apinot explain "<query>"` with full East African error catalog.

### Phase 3: Alerts & Distribution
* Add headless periodic runner (`apinot daemon --interval 15m`) sending JSON payloads to Slack/Telegram webhooks.
* Set up automated multi-arch GitHub release builds via GoReleaser (Linux x86/arm64, macOS Apple Silicon/Intel, Windows).

### Phase 4: IDE Integration
* Lightweight TypeScript extension that shells out to `apinot check --json` and binds live balance indicators into the VS Code status bar.
