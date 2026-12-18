# Dependencies

Every package is code that could read your data. So there are few, and each one has a reason.
Checked on 2026-12-18 with govulncheck, `pnpm audit` and Trivy: **no known vulnerabilities**.

## Server (Go)

| Module | Why | Note |
|---|---|---|
| Go standard library | HTTP, TLS, AES-GCM, HKDF, HPKE (ML-KEM-768 + X25519), TOTP, logging | maintained by the Go team |
| `golang.org/x/crypto` | argon2id | only the `argon2` package is used |
| `github.com/coreos/go-oidc/v3` | checks ID tokens of the identity provider | signature checks are nothing to write yourself; brings `go-jose/v4`. Only runs if OIDC is configured |
| `golang.org/x/oauth2` | code flow with PKCE | maintained by the Go team |
| `github.com/jackc/pgx/v5` | PostgreSQL driver | 6 indirect modules, 3 of them `golang.org/x` |

## Browser (npm)

| Package | Why |
|---|---|
| `react`, `react-dom` | user interface |
| `react-router` | pages |
| `@tanstack/react-query` | loading and refreshing data |
| `lucide-react` | icons |
| `@fontsource/inter`, `@fontsource/montserrat` | fonts, served from your own server |

The production tree has 15 npm packages, build tools included it is 64. Build tools (Vite, TypeScript, Tailwind, Vitest)
do not end up in the image.

## Left out on purpose

| Instead of … | we wrote |
|---|---|
| a QR code library | about 340 lines, checked against an independent decoder |
| a chart library | two SVG charts |
| an i18n library | a typed dictionary |
| a web framework, an ORM, JWTs for sessions | standard library, plain SQL, random session tokens |

## On Kubernetes

The Helm chart has no subcharts. The CloudNativePG operator is a separate, optional bundle with a fixed version, and the
PostgreSQL image is pinned by digest.

## Rules

- New npm versions are used after 7 days at the earliest; malicious releases are usually found before that.
- Install scripts never run. The lockfile pins every file by hash.
- Dependabot proposes updates weekly, security updates at once. Nothing is merged without green CI.
