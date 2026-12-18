# Security architecture

This page says what Coverstack protects, how, and where the protection ends.

## In short

- Every account has its own **vault** with its own random key. Contracts, plans, accounts and documents are encrypted
  before they reach the database.
- A stolen database, a stolen backup or a curious admin cannot read a vault.
- Two-factor sign-in is mandatory by default.
- There is no telemetry and no outgoing connection. Coverstack never asks for bank credentials and never connects to a bank.

## Threat model

| Attacker has … | Result |
|---|---|
| the database or a backup | Sees ciphertext and the metadata listed below. Cannot even start guessing passwords: the server key is missing. |
| database **and** server key | Must guess the password or recovery key of each user. Every guess costs argon2id with 64 MiB. A weak password can fall, a good one does not. Can read the second-factor seeds. |
| admin rights in Coverstack | Sees user names, roles and the time of the last sign-in. Can lock and delete accounts. Cannot read or reset a vault. |
| a password, but not the second factor | Cannot sign in. |
| full control of the **running** server | Can read the vaults of people who sign in while it lasts: the server decrypts in memory. No server-side encryption prevents this. Run Coverstack on a host you trust. |
| an unlocked browser | Sees what you see, until the session ends (30 minutes without activity, 12 hours at most). |

## Encryption

```
password ──argon2id──┬─► verifier (stored, checks the password)
   + server key      └─► wraps ─┐
recovery key (160 bit) ─► wraps ─┼─► data key (random, 256 bit) ─► AES-256-GCM ─► records, documents
session token ──────────► wraps ─┘
```

- **argon2id** with 64 MiB, 3 passes and 2 lanes. Verifier and wrapping key are derived separately (HKDF-SHA-256), so
  the stored verifier does not help to open the vault. The server key enters both as a pepper.
- **AES-256-GCM** from the Go standard library with random nonces. Every ciphertext is bound to its user, kind and id,
  so it cannot be moved to another account or record. Records are padded to multiples of 512 bytes.
- **Sessions:** the browser holds a random 256-bit token. The server stores its hash, and the data key wrapped with a key
  derived from the token. This copy is deleted at sign-out, or a few minutes after the session has expired.
- **Second factor:** the TOTP seed is encrypted with the server key. Used codes are rejected. The second factor protects the
  sign-in; it is not part of the encryption.

## What stays readable in the database

User names, roles, sign-in times, IP addresses and browser names of sessions, the security log (kept for 180 days), and per
record its kind, approximate size and timestamps. Someone with the database can see that a user has 14 contracts and 2
accounts. Not which, with whom or for how much.

## Access

- All queries are limited to the signed-in user. Tests check every route against other users, missing sessions and missing roles.
- Cookie: `__Host-` prefix, `HttpOnly`, `Secure`, `SameSite=Strict`. State-changing requests from other origins are refused.
- Limits per network (IPv6 per /64) and per user and network, so that nobody can lock somebody else out. Wrong second-factor
  codes end the sign-in.
- Password change, recovery key, export, removal of the second factor and account deletion ask for the password again. A
  password change or recovery signs out all other devices.
- Invitations are valid for 72 hours and once. The link carries its token after the `#`, which browsers do not send to
  servers, so it shows up in no log.
- Own security log per user: sign-ins, failures and changes, with time and IP address. The database refuses changes to it.

## Browser

Content Security Policy `default-src 'none'` without inline code, Trusted Types enforced with no policy allowed, no
third-party requests, fonts and icons are built in. API answers are not cached. An idle browser signs itself out.
Uploads are limited to PDF, PNG and JPEG (checked by content), and are always served as downloads in a sandbox.

## Operation

- Distroless image without shell, non-root, read-only file system, all capabilities dropped. The database network has no
  way to the outside.
- **TLS is your job:** put a reverse proxy in front or set `CS_TLS_CERT_FILE` and `CS_TLS_KEY_FILE`. Set
  `CS_TRUSTED_PROXIES`, otherwise all users share the proxy's address for rate limits.
- **Better not on the open internet.** A VPN or your home network is the right place for this kind of data.
- **Backups:** back up the database *and* `secrets/encryption_key`, in different places. Without the key nobody can sign in.
- `coverstack reset-totp <user>` on the server removes a lost second factor. The password is still required.

## Known limits

- If you lose both password and recovery key, your data is gone. There is no back door, for us neither.
- Somebody who can write to the database can delete records or put back an older version of a record. Coverstack does not
  detect this.
- The export is a readable file. Delete it when you no longer need it.
- There has been no external audit so far.
