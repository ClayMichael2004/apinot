# Contributing to apinot

Thank you for helping improve **apinot**. Whether you are fixing a provider adapter, adding a verified error rule, tightening security, or clarifying documentation, please follow the standards below so every contribution keeps the CLI fast, honest, and safe for teams using real production credentials.

- **Discord Community:** https://discord.gg/Ex7RMN2pC
- **GitHub Issues & PRs:** https://github.com/ClayMichael2004/apinot

---

## 1. Core Project Principles

1. **Local-first & zero telemetry:** Never add analytics, tracking pings, update checks, or background network requests to any non-provider host. See [SECURITY.md](SECURITY.md).
2. **V1-only scope (V2 frozen):** Do not introduce parked V2 concepts (`v2.md`, cloud dashboards, org sync, billing, auth, or server-side databases) while V1 is active. Unsolicited V2 PRs will be closed.
3. **Honest status reporting:** Never fake or estimate wallet balances.
   - Use `ModeBalance` only when the provider returns an official balance/credit count.
   - Use `ModeProbe` (`OK` / `WARN` / `CRITICAL` / `UNVERIFIED` / `UNKNOWN`) when an API only exposes credential or reachability verification.
4. **Strict lowercase branding:** Always write **`apinot`** in lowercase across code, UI copy, CLI help text, and docs (only POSIX environment variables such as `APINOT_WEBHOOK_URL` or `APINOT_SKIP_CHECKSUM` use uppercase).
5. **Plain-English UX:** Write CLI help, error messages, and `explain` fixes in clear, everyday language—avoid unexplained acronyms where a short plain gloss helps developers act quickly.

---

## 2. Mandatory Security Rules

Every pull request must preserve apinot's security contract:

- **Never commit or expose secrets:** Never commit `.env` files, real API keys, tokens, or live webhook URLs. Every user-facing error, JSON field, or webhook message must scrub secrets through `config.ScrubSecrets` / `config.Redact`.
- **Hardened HTTP clients:** Enforce TLS 1.2+, keep redirects disabled (`http.ErrUseLastResponse`), set explicit timeouts, and cap response reads (`io.LimitReader`). Always validate webhook URLs via `config.ValidateWebhookURL` (HTTPS required for remote hosts; link-local and cloud metadata endpoints blocked).
- **Safe file writes & locking:** Persist config and state files atomically with owner-only permissions (`0700` directories, `0600` files) via `config.WriteFileAtomic` or `alert.SaveState`, and use exclusive file locking when mutating shared state (`state.json`).
- **Self-hosted Web UI assets:** Never add external CDNs, remote `<script>` tags, or external fonts to `web/templates/`. All styles, logos, and scripts must be self-hosted and pass the strict CSP (`frame-ancestors 'none'`) in `web/templates/handler.go`.

---

## 3. Local Development Setup

- **Go toolchain:** Use the Go version declared in [go.mod](go.mod).
- **Templates (`web/templates/*.templ`):** Install `templ` (`v0.3.1118` matching `go.mod`) and run `templ generate` after editing any `.templ` file.
- **Offline CSS (`web/templates/assets/styles.css`):** After adding or changing Tailwind utility classes in `.templ` files, recompile minified Tailwind v3 CSS cleanly and commit both the `.templ`, generated `*_templ.go`, and updated `styles.css`.
- **Building from source:**
  - Core CLI: `go build ./cmd/apinot`
  - CLI with embedded offline Web UI: `go build -tags webui ./cmd/apinot`
  - Standalone web server: `go build ./cmd/web`

---

## 4. Adding Providers or `explain` Rules

### Adding or updating a provider (`internal/providers/<name>/`)
1. Implement the `Provider` interface in its own subpackage under `internal/providers/` and register it cleanly.
2. Support per-account env var overrides using `resolver.ResolveWithOverride` (never silently fall back to default env vars when a named check specifies an explicit override variable).
3. Handle non-JSON responses, `NaN`/`Inf` numeric values, HTTP timeouts, and context cancellation explicitly.
4. Keep unit tests 100% offline and deterministic using `net/http/httptest`—never make live network calls during `go test`.

### Adding or updating error rules (`internal/translator/`)
1. **Verified codes only:** Add only real, documented status/error codes from official provider documentation or verified gateway responses. Never guess or invent error codes.
2. **Preserve precision & speed:** Avoid unanchored short numeric regexes that cause false positives in multi-megabyte log scans, and keep matcher ordering accurate when codes overlap across providers.
3. **Run benchmarks on matcher changes:** Verify performance with `go test -bench=. ./internal/translator/...`.

---

## 5. Required Checks Before Opening a PR

All four checks below must pass cleanly with zero warnings before submitting a PR:

```bash
go vet ./...
go vet -tags webui ./...
go test -count=1 -race ./...
go test -count=1 -race -tags webui ./cmd/... ./web/...
```

If you modify `web/templates/`, also inspect the rendered HTML or headless browser output to verify layout, contrast, and asset loading.

---

## 6. Branching, Commits & PR Process

1. Always branch off the latest `main` (`feat/...`, `fix/...`, `docs/...`, `refactor/...`). Never push directly to `main`.
2. Keep pull requests focused—do not bundle unrelated cleanups or formatting changes with your feature or fix.
3. Use clear conventional commit prefixes (`feat:`, `fix:`, `docs:`, `test:`, `chore:`).
4. Describe *what* changed, *why*, and what tests you ran in the PR description.
5. **AI-assisted contributions:** Disclose AI usage honestly in the PR template, and verify that **you personally read, understand, and tested every line** before opening a PR. Low-effort or unverified AI spam PRs will be closed without review.
6. **Code of Conduct:** All contributors must follow [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).

---

## 7. Reporting Security Issues

If you discover a vulnerability or secret-leak risk, **do not** open a public GitHub issue with exploit details or credentials. Follow the private reporting process in [SECURITY.md](SECURITY.md).
