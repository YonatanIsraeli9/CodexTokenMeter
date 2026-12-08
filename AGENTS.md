# TokenMeter working rules

- Keep the application local-only: no tracking, telemetry, external API calls or uploading Codex logs.
- Never commit real session logs, screenshots showing prompts, credentials or personal data.
- Show quota readings only when present in recorded Codex events; do not invent balances or reset times.
- Reasoning token counts are included in output tokens; do not count them twice.
- Maintain Hebrew RTL and English, dark and light themes, and Windows portability.
- Prefer Go standard library; avoid extra dependencies or unnecessary large binaries.
- Run `go test ./...`, `go vet ./...`, and a Windows cross-build for changes.
- Never claim real-Windows runtime tests occurred unless they actually did.
- Keep release notes and README aligned with implemented behavior.
