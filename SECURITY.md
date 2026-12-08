# Security and privacy

TokenMeter reads local Codex JSONL sessions. Session files and prompt text can contain
sensitive information. **Never upload raw session logs** to this repository or a public issue.

- App runs only on `127.0.0.1` at a random local port with a random per-run URL prefix.
- It doesn't require a ChatGPT password, session cookie, API key, or external service.
- It displays logged quota snapshots; it does **not** log in to your account.
- "Hide prompts" hides message text in the interface, but it does not rewrite/delete session logs.
- CSV export intentionally excludes prompt content; make sure other metadata is safe before sharing.
- The local server has not undergone an independent security audit. Avoid exposing it via proxies, tunnels or port forwarding.
- Report vulnerabilities privately to the repository owner; do not post exploit details or sensitive logs publicly.

**Before publishing a release:** test on a clean Windows system, inspect build artifact, check
Windows Defender, and verify user-visible counts against the source logs.
