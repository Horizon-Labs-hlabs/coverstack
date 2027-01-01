# Sign-in with your identity provider (OIDC)

Coverstack works with any OpenID Connect provider that supports the authorization code flow, for example Keycloak,
Authentik, Entra ID or Dex. It is off until you configure it.

## Why there is still a vault password

Your provider proves *who you are*. It does not get a key to your data, and neither does Coverstack: if a sign-in at the
provider were enough to open the vault, anyone in control of the provider or the server could open it too. So you sign in
with your provider and then open the vault with your own password. The provider takes the place of the authenticator app.

## Setup

1. Register a confidential client at your provider with this redirect URI:
   `https://coverstack.example.com/api/auth/oidc/callback`
2. Configure Coverstack (`deploy/.env` with Compose, `config.oidc` in the [Helm chart](kubernetes.md)):

| Variable | Default | Meaning |
|---|---|---|
| `CS_OIDC_ISSUER` | – | address of the provider, exactly as in its discovery document; `https` required |
| `CS_OIDC_CLIENT_ID` | – | client ID |
| `CS_OIDC_CLIENT_SECRET` | – | client secret; or from a file with `CS_OIDC_CLIENT_SECRET_FILE` |
| `CS_OIDC_NAME` | `SSO` | name on the sign-in button |
| `CS_OIDC_SCOPES` | `openid profile email` | requested scopes |
| `CS_OIDC_GROUPS_CLAIM` | `groups` | claim of the ID token that lists the groups |
| `CS_OIDC_ALLOWED_GROUPS` | – | who may sign in and create an account: groups separated by commas, or `*` for everybody your provider lets through. Empty: only accounts that were linked before |
| `CS_OIDC_ADMIN_GROUPS` | – | members become admins. The role follows the group at every sign-in |

`CS_BASE_URL` must be set to the public address.

### Keycloak

Keycloak sends no groups by default. Under *Clients → coverstack → Client scopes → coverstack-dedicated* add a mapper of the
type **Group Membership** with the token claim name `groups` and *Add to ID token* switched on. It has to be a group, not a role.
`coverstack-users` and the full path `/coverstack-users` both work; a subgroup needs its full path.

### "Your account with the provider has no access here"

The log says why (`docker compose logs app`, or `kubectl -n coverstack logs deploy/coverstack`):

- `the provider sent no groups`: the mapper is missing, or the claim has another name than `CS_OIDC_GROUPS_CLAIM`.
- `none of the groups is allowed`: compare the group name with `CS_OIDC_ALLOWED_GROUPS`, letter by letter.

## Accounts

- **New people** who are allowed in choose a user name and a vault password at their first sign-in and get a recovery key.
- **Existing accounts** are linked under *Profile & security*. Do this before the first sign-in through the provider, otherwise
  that sign-in creates a second, empty account. Coverstack never links by user name or e-mail address, because
  that would let whoever controls those fields take over an account.
- A linked account without an authenticator app can only sign in through the provider.
- **Provider gone?** `docker compose exec app /coverstack unlink-oidc <user>` removes the link on the server. The password is still required.
- The last admin keeps the role, even without the group.

## Good to know

- Removing somebody at the provider stops new sign-ins. A session that is already open runs until it ends (30 minutes without
  activity, 12 hours at most, or 7 days if the person chose to stay signed in). To end it at once, lock the account in Coverstack.
- Signing out of Coverstack does not sign you out at the provider.
- Code flow with PKCE (S256), `state` and `nonce`. Coverstack stores the issuer and your ID there, no tokens.
