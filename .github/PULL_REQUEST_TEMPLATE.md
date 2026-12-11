## Summary
<!-- Briefly describe what this PR changes and why. Link any related issue (`Fixes #...`). -->


## Type of Change
- [ ] Bug fix (non-breaking fix for an issue)
- [ ] New provider adapter or verified `explain` error rule (V1 local-first scope)
- [ ] Documentation / Web UI improvement
- [ ] Security, performance, or test hardening

## Testing & Verification
<!-- Paste the commands you ran (`go vet`, `go test -race`, etc.) and confirm results. -->
- [ ] `go vet ./...`
- [ ] `go vet -tags webui ./...`
- [ ] `go test -count=1 -race ./...`
- [ ] `go test -count=1 -race -tags webui ./cmd/... ./web/...`

## AI Assistance Disclosure
- [ ] No AI coding tools were used for this PR
- [ ] AI tools were used, and **I personally read, understand, and tested every line**

## Contributor Checklist
- [ ] This PR stays strictly within **V1 local-first scope** (does not introduce `v2.md`, cloud sync, auth/billing, or server-side databases).
- [ ] I followed [CONTRIBUTING.md](../CONTRIBUTING.md) and [SECURITY.md](../SECURITY.md).
- [ ] No API keys, tokens, `.env` files, live webhook URLs, or external CDN scripts (`web/templates/`) were added.
- [ ] If `.templ` files were edited, I ran `templ generate` and recompiled `web/templates/assets/styles.css`.
- [ ] Error codes added to `internal/translator/` are strictly verified from official docs or real responses (not guessed).
