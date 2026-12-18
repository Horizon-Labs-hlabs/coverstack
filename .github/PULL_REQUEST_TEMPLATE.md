## What and why

<!-- What does this change and which problem does it solve? Link the issue: Closes #… -->

## How was it tested?

<!-- Tests added/updated, manual checks, screenshots for UI changes (invented data only). -->

## Checklist

- [ ] `docker build .` and `scripts/test-db.sh` succeed
- [ ] Tests added or updated for changed logic
- [ ] New user data is encrypted; nothing personal reaches logs, the audit log or plaintext columns
- [ ] New UI texts added to both `de.ts` and `en.ts`
- [ ] New migration instead of editing a released one (if the schema changed)
- [ ] No new dependency, or its need and its security record are explained
