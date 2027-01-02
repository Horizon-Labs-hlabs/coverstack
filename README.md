<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/coverstack-logo-light.svg">
    <img src="docs/assets/coverstack-logo.svg" alt="Coverstack" width="420">
  </picture>
</p>

<p align="center">
  <b>Your insurance, pension plans and monthly finances in one encrypted place. Self-hosted.</b>
</p>

<p align="center">
  <a href="https://github.com/Horizon-Labs-hlabs/coverstack/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/Horizon-Labs-hlabs/coverstack/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/Horizon-Labs-hlabs/coverstack/releases"><img alt="Latest version" src="https://img.shields.io/github/v/tag/Horizon-Labs-hlabs/coverstack?sort=semver&label=version"></a>
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-blue"></a>
  <a href="https://github.com/Horizon-Labs-hlabs/coverstack/pkgs/container/coverstack"><img alt="Container image on ghcr.io" src="https://img.shields.io/badge/image-ghcr.io-2496ED?logo=docker&logoColor=white"></a>
  <img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="PostgreSQL 18" src="https://img.shields.io/badge/PostgreSQL-18-4169E1?logo=postgresql&logoColor=white">
</p>

<p align="center"><a href="https://hlabs.biz/coverstack.html">Website</a> · <a href="README.de.md">Deutsch</a> · <a href="docs/security.md">Security</a> · <a href="docs/dependencies.md">Dependencies</a> · <a href="docs/kubernetes.md">Kubernetes</a> · <a href="docs/oidc.md">OIDC</a> · <a href="CHANGELOG.md">Changelog</a></p>

Which insurance do I have, and what does it cover? Who do I call after an accident? What will be debited in March?
What will my pension plan be worth? Coverstack answers this without digging through folders.

<p align="center"><img src="docs/screenshots/dashboard.jpg" alt="Overview: money left per month, average spending, insurance per year, assets, a chart of planned spending for 12 months, the next bookings and cancellation deadlines" width="100%"></p>

## What it does

**Protection**
- Thirteen [types of insurance](#insurance-types), each with the fields that fit it.
- Combined policies: several insurances in one contract, also with a pension plan such as Rürup with disability cover. One contact, such as your broker, for any number of contracts.
- Links to your papers in Paperless-ngx or another archive, next to the encrypted documents in Coverstack.
- [Pension plans](#pension-plans-and-investments): Riester, Rürup, the new Altersvorsorgedepot, company and private pensions.
- Disability insurance: what you pay and what you get in the end, with the agreed yearly increases.
- Contact person, claims hotline and customer portal, one click away.
- Term and notice period. Coverstack works out the day by which you have to cancel.
- Documents (PDF, PNG, JPEG), stored encrypted.

**Money**
- Enter your salary, fixed costs and savings plans with their interval: monthly, quarterly, yearly and more.
- Skip a payment or change it for single months: a bonus that is not paid, unpaid leave.
- Balances with history: a new balance takes seconds, and interactive charts show growth and decline per period and account.
- A dashboard to look at or to show: assets, pensions and cover in full screen, details on a click.
- The monthly plan shows up to 36 months at a time, ahead and back: what comes, what goes and what is left. Insurance is already included.
- Plan holidays and purchases with several payments, each in the month it is due.
- Accounts and assets: net worth, and the expected balance at the end of each month.

**Together**
- **Made for phones:** add it to the home screen as an app, stay signed in for 7 days and get a reminder once a month to
  update your balances.
- **Household:** share rent, insurance and holidays, and keep monthly budgets for groceries or leisure. Only your part
  counts in your own plan.
- **Settling up:** Coverstack works out who owes whom this month, half and half or by your own split.
- **Sharing:** let somebody read single areas, for example only your insurance or only your investments. You can end it at any time.

Coverstack plans with what you enter. It does not connect to your bank and gives no financial advice.

| | |
|---|---|
| ![Monthly plan with stacked spending, income marks and the expected balance](docs/screenshots/forecast.jpg) | ![Disability insurance with monthly pension, term, yearly increases and contact person](docs/screenshots/insurance.jpg) |
| Monthly plan | Insurance in detail |
| ![Household with shared costs, own part, budgets and who owes whom](docs/screenshots/household.jpg) | ![Sharing: own areas with their readers and what others share](docs/screenshots/sharing.jpg) |
| Household with budgets | Sharing single areas |
| ![Altersvorsorgedepot with basic and child subsidy and the possible growth](docs/screenshots/pension.jpg) | ![Dashboard with net worth, savings, insurance and how the assets develop](docs/screenshots/review.jpg) |
| Pension plan with subsidy | Dashboard |
| ![Net worth over one year with the balance of every account on one day, and growth and decline per month](docs/screenshots/wealth.jpg) | <img src="docs/screenshots/phone.jpg" alt="Coverstack on a phone: overview with key figures, planned spending and the tab bar at the bottom" width="220"> |
| Net worth to explore | On the phone |

<sub>Screenshots show invented data. The interface is available in German and English, light and <a href="docs/screenshots/dashboard-dark.jpg">dark</a>.</sub>

## Insurance types

Each type has its own fields. Typical benefits are added with a click, and you can add your own.

| Type | Fields, for example |
|---|---|
| Liability | sum insured, tariff for single, couple or family |
| Household contents, building | sum insured or 1914 value, living space, natural hazards, gross negligence, waiver of underinsurance |
| Car | liability, partial or full cover, no-claims classes, deductibles, mileage, who may drive |
| Disability | monthly pension, how long you are insured and how long it pays, yearly increases, deferral period, gross premium |
| Life | term life, endowment or annuity, death benefit, guaranteed and expected payout, surrender value, beneficiary |
| Health | statutory, private or supplementary, refunds, daily sickness allowance, employer contribution |
| Long-term care | allowance, costs or pension, amount per care grade, waiting period, state subsidy |
| Supplementary dental | refund for dentures and treatment, cleaning, limits in the first years |
| Legal protection | sum insured, waiting period |
| Accident | basic sum, progression with the payout for full disability, death benefit, pension |
| Travel | sum insured, longest trip, region |
| Pet | owner's liability, surgery or full cover, limit per year, refund and rate of the vet |

There is also *Other* for everything else, and the combined policy for several insurances in one contract. It can include a pension plan: its share of the payment counts as saving, the rest as insurance.

## Pension plans and investments

| Plan | What Coverstack works out |
|---|---|
| Altersvorsorgedepot (from 2027) | basic and child subsidy, and what to pay for the full subsidy |
| Riester | subsidies from income and children, with the new rules from 2027 if you want |
| Rürup (Basisrente) | the highest tax saving per year with your marginal tax rate |
| Company pension, private pension | employer contribution, guaranteed and expected values as stated by the provider |

Savings plans, savings accounts and building society contracts have their own fields too, with a goal and the year you want to
reach it.

The possible growth uses the return you assume, before tax and inflation. It is a calculation aid, not a promise.

## Security first

- **Encrypted per user and area.** Every area has its own key, and only its readers can open it. Your keys are protected by your password. A database dump shows no contract, no
  amount and no name of an insurer. CI checks exactly this on every change.
- **Admins see no content.** They invite, lock and delete accounts. They cannot read or reset a vault.
- **Two factors by default.** Authenticator app or your own [identity provider](docs/oidc.md), recovery key for emergencies.
- **Sharing without a back door.** Keys are handed over with post-quantum hybrid encryption (ML-KEM-768 + X25519). Ending access changes the key.
- **Few dependencies.** 4 direct Go modules, 7 npm packages in the browser. [Each one has a reason](docs/dependencies.md).
- **No telemetry, no third-party requests.** The server only contacts your identity provider, if you set one up, and the push service of browsers with notifications switched on.

The [security architecture](docs/security.md) explains the threat model and also what Coverstack *cannot* protect against.

## Quick start

You need Docker with Compose.

```sh
git clone https://github.com/Horizon-Labs-hlabs/coverstack.git
cd coverstack/deploy
./gen-secrets.sh
docker compose up -d --build
docker compose logs app | grep setup_token
```

Open <http://localhost:8080> and create the first account with the token. It is valid for one hour. Then scan the QR code
with your authenticator app and write down the recovery key.

> [!IMPORTANT]
> Back up the database and `deploy/secrets/encryption_key`, in different places. Without the key nobody can sign in.

**Use the ready-made image** instead of building it yourself: release images for amd64 and arm64 are on
`ghcr.io/horizon-labs-hlabs/coverstack`. Put this line into `deploy/.env`:

```sh
CS_IMAGE=ghcr.io/horizon-labs-hlabs/coverstack:latest
```

Then start it with `docker compose pull app && docker compose up -d`, without `--build`. Every image since 0.1.1 has a
signed build provenance. Check it with
`gh attestation verify oci://ghcr.io/horizon-labs-hlabs/coverstack:latest --repo Horizon-Labs-hlabs/coverstack`.

For access from other devices put a reverse proxy with TLS in front. A VPN or your home network is a better place than the
open internet.

## Kubernetes

`deploy/kubernetes/` has a Helm chart with PostgreSQL (CloudNativePG) and bundles for Rancher Fleet. A release is rolled out by
a Git commit. [Guide](docs/kubernetes.md)

## Configuration

Set these in `deploy/.env`. The two TLS files and an external database need an entry in the Compose file.

| Variable | Default | Meaning |
|---|---|---|
| `CS_BASE_URL` | – | public address, e.g. `https://coverstack.example.com` |
| `CS_PORT` | `127.0.0.1:8080` | published address (Compose) |
| `CS_TRUSTED_PROXIES` | – | IPs or networks of your reverse proxy |
| `CS_REQUIRE_MFA` | `true` | second factor for every account |
| `CS_SESSION_IDLE` / `CS_SESSION_MAX` | `30m` / `12h` | end of a session without activity / at the latest |
| `CS_SESSION_REMEMBER` | `168h` | how long "stay signed in on this device" lasts, `0` does not offer it |
| `CS_PUSH` | `true` | notifications for users who switch them on |
| `CS_TLS_CERT_FILE`, `CS_TLS_KEY_FILE` | – | TLS without a reverse proxy |
| `CS_DATABASE_URL` | – | your own PostgreSQL 18 instead of the bundled one |
| `CS_OIDC_…` | – | sign-in with your identity provider, see [docs/oidc.md](docs/oidc.md) |
| `CS_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

Every secret can come from a file: `CS_ENCRYPTION_KEY_FILE`, `CS_DB_PASSWORD_FILE`, `CS_DATABASE_URL_FILE`.

**Lost your phone?** `docker compose exec app /coverstack reset-totp <user>` removes the second factor. The password is still required.

**Update:** `git pull && docker compose up -d --build`, or `docker compose pull app && docker compose up -d` with the
ready-made image. Migrations run on start. Make a backup first:
`docker compose exec db pg_dump -U coverstack -Fc coverstack > coverstack.dump`

## Tech stack

Go (standard library, pgx), PostgreSQL 18, React 19, TypeScript, Tailwind. One static binary with the web app inside, in a
distroless image of about 6 MB (compressed).

[CONTRIBUTING.md](CONTRIBUTING.md) shows how to build and test. Please report security issues [privately](SECURITY.md).

## License

[AGPL-3.0](LICENSE). [Coverstack](https://hlabs.biz/coverstack.html) is a project of [Horizon Labs](https://hlabs.biz).
