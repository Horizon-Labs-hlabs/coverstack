# Changelog

All notable changes to Coverstack are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/). Database migrations run automatically on start.

## [Unreleased]

## [0.3.0] - 2027-01-02

### Added
- **Pension plans in combined contracts,** for example Rürup with disability cover: one payment, one term, one contact. The share
  of the pension plan counts as saving, the rest as insurance, in the monthly plan, the dashboard and the lists.
- Rürup: the tax savings include the disability cover in the same contract if more than half of the payment goes into the pension.

### Fixed
- Pension savings account and Riester under the new rules: whoever is subsidised only through their spouse gets at most €175 basic
  allowance, and both allowances follow from the spouse's payments. New fields for this in the contract.
- Allowances in the first and last year of a contract are no longer cut by months. They follow from what is paid in that year.

## [0.2.0] - 2027-01-01

### Added
- **Made for phones:** tab bar at the bottom, dialogs that rise from the bottom edge, rows instead of wide tables and larger
  buttons. Coverstack can be added to the home screen as an app.
- **Stay signed in for 7 days** on your own device. A choice at the sign-in, preselected on phones. `CS_SESSION_REMEMBER` sets the
  time, `0` removes the choice.
- **Monthly reminder** to update your balances, as a notification on the day you choose in your profile. It contains no
  names and no amounts. On iPhone and iPad it needs the app on the home screen. `CS_PUSH=false` switches notifications off.
- **Net worth you can explore:** choose the period and the accounts, see the value and every account on each day, and growth and
  decline per month. Newly entered accounts do not count as growth.
- **Look back in the monthly plan:** page through earlier and later periods, with the balances you entered at the time.
- **Long-term care insurance** as a new type.
- **Fields for savings plans, savings accounts and building society contracts** with goal, target year and possible growth.
- More fields for existing types: natural hazards, 1914 value, gross negligence, insured and paid until, gross premium, deferral
  period, surrender value, beneficiary, annuity factor, type of company pension, kind of pet insurance and others.

### Changed
- Disability insurance: the payout counts until the pension ends, which can be later than the insurance.
- Hints where contributions are already taken from the net salary, so that they do not count twice.
- Helm chart: notifications open port 443 for outgoing connections (`networkPolicy.pushEgress`). Set `config.push: false` to
  keep it closed.
- After signing in you return to the page you wanted to open.

## [0.1.7] - 2026-12-25

### Security
- PostgreSQL image for Kubernetes updated to the build of 2026-12-21, with fixes for OpenSSL, glibc and shadow. The database
  restarts once during the rollout.
- pgx 5.14.0 fixes three vulnerabilities in functions that Coverstack does not use.

### Changed
- Updated the other Go and web dependencies.

## [0.1.6] - 2026-12-19

### Changed
- The page *For your adviser* is now called *Dashboard*.

## [0.1.5] - 2026-12-19

### Added
- **For your adviser:** one page with assets, savings, pension plans and insurance, made to be shown. Details open on a click, sections
  can be hidden, and full screen leaves out the menu. The monthly budget with your income is hidden until you switch it on.
- **Balances over time:** enter a new balance instead of editing the account, or update all accounts in one list. Earlier balances
  are kept and show how your net worth develops. Old balances are marked.
- **Exceptions:** leave out a bonus once, or enter another salary for single months, for example for unpaid leave. Works for
  every regular income, cost and savings plan. The monthly plan shows the usual amount and the reason.
- Single payments such as a bonus have a button of their own.
- The balance of your checking account is estimated for today from the last one and the planned bookings.

### Fixed
- The monthly plan left out payments when another account had a newer balance than the checking account.

## [0.1.4] - 2026-12-19

### Added
- **Pension plans:** Riester, Rürup, the new Altersvorsorgedepot, company and private pensions under *Savings*. Each has its own page
  with documents, the state subsidy (including the rules from 2027) and how the value may grow with the return you expect.
- Health insurance: hospital pay per day.

## [0.1.3] - 2026-12-19

### Added
- **Values that fit each insurance:** sums insured, no-claims class and deductibles for the car, refunds for private health and
  dental, progression for accident insurance and more. Typical benefits are one click away.
- **Disability insurance:** enter the yearly increases of premium and pension and see what you pay and what you get in the end.
- **Combined policies:** one contract for several insurances. Insurer, contact, payment and term are entered once, the cover of each
  insurance separately. The premium can be split among them.
- **One contact for many contracts:** pick a known contact in a contract, or assign one to several contracts under *Contacts*.
- **Linked documents:** every contract can point to papers in a document archive such as Paperless-ngx. Coverstack stores only the
  encrypted address and never connects to the archive itself.
- The list of insurances shows the most important amount of each policy.

### Changed
- Contacts appear once with all their contracts instead of once per contract. Claims hotlines have their own section.
- A plain number typed as the limit of a benefit becomes an amount: `50000` turns into `50.000 €`.

### Fixed
- The limit of an insurance benefit and the amount and due date of a plan were squeezed in the form and could not be read.
- Signing out could take so long in a browser with a large cache that only reloading the page showed it.
- The back button no longer brings back a page from before signing out.

## [0.1.2] - 2026-12-19

### Added
- The log says why a sign-in through the identity provider was denied: no groups received, or none of them allowed.

### Changed
- Groups from the identity provider also match when they come as a path, as Keycloak does (`/family`).
- **Fleet:** your own settings now come from the Secret `coverstack-values` in the cluster instead of `fleet.yaml`. The Secret
  is required before a rollout, see [docs/kubernetes.md](docs/kubernetes.md).

## [0.1.1] - 2026-12-18

### Changed
- The image is now signed with cosign and has a build provenance attestation.
- The server log holds the route instead of the full path, and only known error codes of the identity provider.

## [0.1.0] - 2026-12-18

First release.

### Added
- **Insurance** with benefits, deductible, insured people, contact person, claims hotline, term, cancellation deadline and
  encrypted documents.
- **Income, fixed costs and savings plans** with their debit interval, from monthly to every two years.
- **Monthly plan** for up to 36 months: income, costs, insurance, savings and plans per month with every booking, and the
  expected balance.
- **Holidays and plans** with several cost items, each with its own due date.
- **Accounts and assets** with net worth.
- **Overview** with the next 30 days and the cancellation deadlines of the next 120 days; **contacts** from all contracts.
- **Encrypted vault per user**, recovery key, mandatory two-factor sign-in, invitations, security log, export and account
  deletion.
- **Household:** shared costs, plans, budgets and expenses, with an adjustable split and monthly settling up. Your own part
  flows into your monthly plan.
- **Sharing:** read access to single areas (insurance, fixed costs, income, savings and investments, plans) for other users.
  Every area has its own key; ending access changes it.
- **Sign-in with OpenID Connect**, with group rules for access and admin role. The vault keeps its own password.
- **Helm chart and Rancher Fleet bundles** with CloudNativePG; releases roll out through a commit.
- German and English, light and dark mode, usable on the phone.
