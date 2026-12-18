# Security Policy

Coverstack holds data nobody should lose. Reports are very welcome.

## Reporting a vulnerability

Please **do not open a public issue**. Use GitHub's private vulnerability reporting
("Security" → "Report a vulnerability") for this repository.

Please include the affected version, the impact and the steps to reproduce. Use invented data only.
You will get a first answer within 3 working days.

## Supported versions

Only the latest release receives security fixes. Target: a patch release **within 72 hours** of a confirmed
critical vulnerability in Coverstack or one of its dependencies.

## What we do to stay secure

- Few dependencies: 4 direct Go modules, 7 npm packages in the browser. See [docs/dependencies.md](docs/dependencies.md).
- CI runs on every change and daily: `govulncheck`, `pnpm audit`, Trivy (fails from MEDIUM), gitleaks, golangci-lint with gosec.
- CI signs up a test account, fills it and searches a database dump for plaintext.
- npm supply chain: lockfile with integrity hashes, no install scripts, 7 days minimum release age, no provenance downgrades.
- Actions and container images are pinned by hash.
- Release images come with an SBOM (SPDX). Releases of the public repository also have build provenance and a keyless cosign signature.

Architecture, threat model and known limits: [docs/security.md](docs/security.md).
