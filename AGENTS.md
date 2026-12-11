# AGENTS.md — Repository Rules for AI Assistants

These instructions apply to any AI coding assistant working in **apinot**. Maintainer review and GitHub server-side Rulesets enforce every boundary below.

## Mandatory Boundaries
1. **Strict V1 local-first scope:** Do NOT introduce `v2.md`, cloud sync backends, user auth/billing, telemetry, or server-side databases (`postgres`, `pgx`, `sqlite`, `gorm`, `ent`).
2. **Never bypass safeguards:** Never attempt to push directly to `main`, approve/merge PRs, weaken CI checks, disable `--race` tests, or allow external CDNs in `web/templates/`.
3. **Strict lowercase branding:** Always write **`apinot`** in lowercase across code, UI copy, CLI `--help`, and docs (only POSIX env vars `APINOT_*` use uppercase).
4. **Zero-telemetry & secret safety:** Outbound calls must only contact official provider hosts or explicit user-configured webhooks (validated with `config.ValidateWebhookURL`). Always scrub errors/logs via `config.ScrubSecrets` and `config.Redact`. Never commit `.env` files or live credentials.
5. **Honest status reporting:** Never fake balances (`ModeBalance` vs `ModeProbe`).
6. **Verified `explain` rules only:** Never invent error codes in `internal/translator/`. Run `go test -bench=. ./internal/translator/...` when touching matcher logic.
7. **Self-hosted Web UI:** After changing `web/templates/*.templ`, run `templ generate` and recompile `web/templates/assets/styles.css` with Tailwind v3 (zero CDN `<script>` or external fonts).

## Verification Before Submitting a PR
All commands below plus `.github/scripts/policy_check.sh` must pass cleanly:
```bash
gofmt -l .
.github/scripts/policy_check.sh
go vet ./...
go vet -tags webui ./...
go test -count=1 -race ./...
go test -count=1 -race -tags webui ./cmd/... ./web/...
```
