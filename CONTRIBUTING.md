# Contributing to Coverstack

Bug reports, ideas, documentation fixes and pull requests are welcome.

- **Security issues** must not be reported publicly – see [SECURITY.md](SECURITY.md).
- For larger changes please open an issue first, so we can agree on the approach.
- Never post real contracts, amounts or screenshots of them. `scripts/demo.py` creates invented data.
- This project follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## Development setup

Only Docker is required; Go and Node run in containers.

```sh
docker build -t coverstack:latest .   # type check, unit tests, build
scripts/test-db.sh                    # API tests against a throw-away PostgreSQL
scripts/smoke.sh                      # end-to-end test of the image, needs Python 3
scripts/go.sh test ./...              # any Go command
scripts/web.sh tsc --noEmit           # any tool of the web app (after pnpm install)
```

| Path | Content |
|---|---|
| `cmd/coverstack` | entry point and commands |
| `internal/vault` | key hierarchy and encryption |
| `internal/auth` | tokens, password rules, TOTP, OIDC, rate limits |
| `internal/planner` | contracts, due dates, forecast, shared costs and budgets (pure functions) |
| `internal/httpapi` | routes, middleware, handlers |
| `internal/db/migrations` | SQL migrations, embedded and applied on start |
| `web/` | React single-page app, embedded into the binary |
| `deploy/` | Docker Compose, Helm chart and Fleet bundles |

## Guidelines

- **User data is encrypted.** New fields belong in the encrypted record, not in a column. Nothing personal in logs.
- **Access:** load records through the helpers in `internal/httpapi/spaces.go`. They check who may read and who may write.
- **Dependencies:** standard library first. A new dependency needs a good reason – see [docs/dependencies.md](docs/dependencies.md).
- **Money** is an integer number of cents, **dates** are calendar days without a time zone.
- **Migrations:** never edit a released one, add a new `000N_description.sql`.
- **UI texts** go into both `web/src/lib/de.ts` and `web/src/lib/en.ts`; the type check enforces it.
- **Style:** `gofmt`, `golangci-lint` and `tsc` must pass. Comments say *why*.

By contributing you agree that your contribution is licensed under the [AGPL-3.0](LICENSE).
