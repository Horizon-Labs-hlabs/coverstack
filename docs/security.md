# Security architecture

This page says what Coverstack protects, how, and where the protection ends.

## In short

- Every account has its own **vault**. Contracts, plans, accounts and documents are encrypted before they reach the database,
  with a separate key for every area.
- Sharing hands over the key of one area, sealed for one person. Nothing else opens with it.
- A stolen database, a stolen backup or a curious admin cannot read a vault.
- Two-factor sign-in is mandatory by default.
- There is no telemetry. The server connects to nobody except your identity provider, if you configure one, and the push service of a browser on which somebody switched on notifications. Coverstack never asks for bank credentials and never connects to a bank.

## Threat model

| Attacker has … | Result |
|---|---|
| the database or a backup | Sees ciphertext and the metadata listed below. Cannot even start guessing passwords: the server key is missing. |
| database **and** server key | Must guess the password or recovery key of each user. Every guess costs argon2id with 64 MiB. A weak password can fall, a good one does not. Can read the second-factor seeds. |
| admin rights in Coverstack | Sees user names, roles and the time of the last sign-in. Can lock and delete accounts. Cannot read or reset a vault. |
| control of your **identity provider** | Can sign in as you up to the question for the vault password. Cannot read anything without it. Can give itself the admin role if admin groups are set, with the limits above. |
| read access you gave | Reads that area, nothing else, and cannot change it. Can keep copies of what was visible. |
| a password, but not the second factor | Cannot sign in. |
| full control of the **running** server | Can read the vaults of people who sign in while it lasts: the server decrypts in memory. No server-side encryption prevents this. Run Coverstack on a host you trust. |
| an unlocked browser | Sees what you see, until the session ends (30 minutes without activity, 12 hours at most; 7 days on a device where you chose to stay signed in). |

## Encryption

```
password ──argon2id──┬─► verifier (stored, checks the password)
   + server key      └─► wraps ─┐
recovery key (160 bit) ─► wraps ─┼─► data key (random, 256 bit) ─► private key of the user
session token ──────────► wraps ─┘                                        │ opens
                                   key of an area or household, sealed ◄──┘
                                   for each member's public key
                                              └─► AES-256-GCM ─► records, documents
```

- **argon2id** with 64 MiB, 3 passes and 2 lanes. Verifier and wrapping key are derived separately (HKDF-SHA-256), so
  the stored verifier does not help to open the vault. The server key enters both as a pepper.
- **AES-256-GCM** from the Go standard library with random nonces. Every ciphertext is bound to its area, kind and id,
  so it cannot be moved to another area or record. Records are padded to multiples of 512 bytes.
- **Sessions:** the browser holds a random 256-bit token. The server stores its hash, and the data key wrapped with a key
  derived from the token. This copy is deleted at sign-out, or a few minutes after the session has expired.
- **Staying signed in** is a choice at every sign-in, and preselected on phones. Such a session ends 7 days after the sign-in, whether it is
  used or not, and has no limit without activity. Use it only on your own device with a screen lock. You see and end
  all sessions in your profile. `CS_SESSION_REMEMBER` changes the time, `0` removes the choice.
- **Second factor:** the TOTP seed is encrypted with the server key. Used codes are rejected. The second factor protects the
  sign-in; it is not part of the encryption.

## Sharing and households

- Every personal area (insurance, fixed costs, income, savings and investments, plans) and every household has its own random
  key. It is stored once per member, sealed for that member with HPKE (RFC 9180) from the Go standard library: X-Wing, which
  combines ML-KEM-768 with X25519, plus HKDF-SHA-256 and AES-256-GCM.
- Public keys and sealed keys are also protected with the server key. Someone who can only write to the database cannot slip
  in their own key and wait for the next share.
- **Readers read, only owners write.** In a household every member writes. The server checks this in one place for all
  routes, and tests try every route as a reader, as a stranger and as a former member.
- Giving access needs the password. Household invitations must be accepted before any cost counts in somebody's plan.
- **Ending access changes the key:** Coverstack creates a new one and re-encrypts all records and documents of the area in the
  same transaction. The former member cannot read later versions, not even with a copy of the database. What they have
  read or exported before, nobody can take back.
- If the owner of a household deletes their account, it passes to the member who has been there longest.

## Identity provider

Optional, see [oidc.md](oidc.md). Code flow with PKCE, `state` and `nonce`; signature, issuer, audience and expiry of the ID
token are checked. The provider replaces the second factor, never the vault password. Accounts are linked only by their
owner, with the password, and never by a matching name or e-mail address. No provider tokens are stored.

## What stays readable in the database

Who shares which area with whom, who belongs to which household, the ID at the identity provider, user names, roles, sign-in times, IP addresses and browser names of sessions, the security log (kept for 180 days), and per
record its kind, approximate size and timestamps. Someone with the database can see that a user has 14 contracts and 2
accounts. Not which, with whom or for how much.

Also readable: who wants the monthly reminder, on which day and in which time zone, and how many devices get it.

## Notifications

They are off until a user switches them on for a device. `CS_PUSH=false` removes them for everybody.

- The text is always the same: a reminder to update the balances. It contains no name, no amount and no account.
- It is encrypted for the browser (RFC 8291). The push service of Google, Mozilla, Apple or Microsoft cannot read it, but
  sees the address of your server and when it sends something.
- The address of a device is stored encrypted with the server key, not with the user's key, because reminders go out while
  nobody is signed in. With it, somebody can at most send a notification, and only together with the server key.
- The server sends only to hosts of these four services, so a made-up address cannot reach your internal network.

## Access

- All queries are limited to the areas of the signed-in user and those shared with them. Tests check every route against other users, missing sessions and missing roles.
- Cookie: `__Host-` prefix, `HttpOnly`, `Secure`, `SameSite=Strict`. State-changing requests from other origins are refused.
- Limits per network (IPv6 per /64) and per user and network, so that nobody can lock somebody else out. Wrong second-factor
  codes end the sign-in.
- Password change, recovery key, export, removal of the second factor, sharing, linking a provider and account deletion ask for the password again. A
  password change or recovery signs out all other devices.
- Invitations are valid for 72 hours and once. The link carries its token after the `#`, which browsers do not send to
  servers, so it shows up in no log.
- Own security log per user: sign-ins, failures and changes, with time and IP address. The database refuses changes to it.

## Browser

Content Security Policy `default-src 'none'` without inline code, Trusted Types enforced with a single policy that
lets only the service worker `/sw.js` through, no third-party requests, fonts and icons are built in. API answers are not cached. An idle browser signs itself out, unless you chose to
stay signed in. The service worker only shows notifications. It stores nothing and does not see your requests.
Uploads are limited to PDF, PNG and JPEG (checked by content), and are always served as downloads in a sandbox.

## Operation

- Distroless image without shell, non-root, read-only file system, all capabilities dropped. The database network has no
  way to the outside.
- On [Kubernetes](kubernetes.md) the app runs under the `restricted` pod security standard, talks to the database over
  verified TLS, and network policies let it reach only DNS, the database and, with OIDC, port 443.
- **TLS is your job:** put a reverse proxy in front or set `CS_TLS_CERT_FILE` and `CS_TLS_KEY_FILE`. Set
  `CS_TRUSTED_PROXIES`, otherwise all users share the proxy's address for rate limits.
- **Better not on the open internet.** A VPN or your home network is the right place for this kind of data.
- **Backups:** back up the database *and* `secrets/encryption_key`, in different places. Without the key nobody can sign in.
- `coverstack reset-totp <user>` on the server removes a lost second factor. The password is still required.

## Known limits

- If you lose both password and recovery key, your data is gone. There is no back door, for us neither.
- Somebody who can write to the database can delete records or put back an older version of a record. Coverstack does not
  detect this.
- Ended access does not reach into the past: somebody may have kept what they were allowed to read.
- Members of a household trust each other: everyone can change and delete entries in it, and there is no history.
- The export is a readable file. Delete it when you no longer need it.
- There has been no external audit so far.
