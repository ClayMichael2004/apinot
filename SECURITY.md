# Security Policy & Trust Model

apinot is built around a strict **local-first, zero-telemetry** contract so engineering teams can verify third-party API balances and credentials without handing secrets to an external monitoring SaaS.

---

## 1. Outbound Network Hosts

apinot **never** sends analytics, telemetry, license pings, or error reports to any third-party control plane.

When `apinot check` or `apinot watch` runs, outbound HTTP/TLS requests are sent **only** to the official endpoints of the providers you have credentials for, plus any webhook URL you explicitly configure:

| Target | Host |
| :--- | :--- |
| Africa's Talking | `https://api.africastalking.com` / `https://api.sandbox.africastalking.com` |
| Mobile Sasa | `https://api.mobilesasa.com` |
| Paystack | `https://api.paystack.co` |
| Flutterwave | `https://api.flutterwave.com` |
| Termii | `https://api.ng.termii.com` |
| Twilio | `https://api.twilio.com` |
| Brevo | `https://api.brevo.com` |
| M-Pesa Daraja | `https://api.safaricom.co.ke` / `https://sandbox.safaricom.co.ke` |
| Wasiliana | `https://api.wasiliana.com` |
| OpenAI | `https://api.openai.com` |
| Google Gemini | `https://generativelanguage.googleapis.com` |
| Resend | `https://api.resend.com` |
| User Alerts | Only webhook URLs configured via `--webhook`, `APINOT_WEBHOOK_URL`, `.apinot.yaml`, or `~/.config/apinot/config.yaml` |

- **No network calls on dry-run:** Run `apinot check --dry-run` to inspect which providers would be checked locally without opening any sockets.
- **No network calls on `explain`:** `apinot explain` operates 100% offline.

---

## 2. Hardening Guarantees in V1

- **Zero API key storage:** apinot never writes API keys to disk. Credentials are read transiently in memory from host environment variables (`--no-dotenv` in CI/Docker) or your local `.env`.
- **Owner-only config & state files:** Global webhook/threshold configuration (`~/.config/apinot/config.yaml`) and watchdog state (`~/.local/state/apinot/state.json`) are created under `0700` directories with `0600` file permissions.
- **HTTP redirects disabled:** Outbound HTTP clients return `http.ErrUseLastResponse` and enforce TLS 1.2+ so upstream redirects cannot bounce `Authorization` headers or `?api_key=` parameters off-domain.
- **Automatic secret scrubbing:** Resolved API secrets, URL query parameters (`?api_key=...`), and webhook path tokens are redacted before errors or details are printed to stdout, JSON, or webhooks.
- **Decoupled core CLI:** The minimal core `apinot` binary excludes embedded web UI assets by default (`apinot-web` or `-tags webui` is separate).

---

## 3. Recommended Practices for Teams

1. **Use host secrets in CI & containers:** Always pass `--no-dotenv` when running with GitHub Secrets, Doppler, Infisical, or HashiCorp Vault.
2. **Scope payout keys:** Where your provider supports scoped or read-only API keys, prefer those over payout/transfer master keys in CI environments.
3. **Verify before running (`--dry-run`):** Inspect detected providers locally with `apinot check --dry-run`.
4. **Build from a pinned commit SHA (regulated environments):**
   ```bash
   git checkout <verified-commit-sha>
   CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o apinot ./cmd/apinot
   ```

---

## 4. Reporting a Vulnerability

If you discover a security issue or credential-exposure bug, please open a private security advisory in the repository rather than posting credentials or exploit details in a public issue.
