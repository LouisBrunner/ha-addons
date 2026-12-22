# AT Protocol PDS

Self-hosted [AT Protocol](https://atproto.com) Personal Data Server, based on the official [bluesky-social/pds](https://github.com/bluesky-social/pds) image.

## Prerequisites

- A public domain pointing to your Home Assistant then HTTPS routing using Cloudflare tunnel, Nginx reverse proxy, etc.

## Configuration

| Option                                   | Required                                  | Description                                                                                                                                              |
| ---------------------------------------- | ----------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `hostname`                               | Yes                                       | Public hostname of your PDS, e.g. `pds.mydomain.com`                                                                                                     |
| `admin_password`                         | Yes                                       | Password for the PDS admin API                                                                                                                           |
| `smtp_url`                               | Yes                                       | URL of the SMTP server to use for sending emails, e.g. `smtps://account:password@provider:port`                                                          |
| `smtp_from`                              | No                                        | Email address to use as the sender of emails sent by the SMTP server (default: `no-reply@hostname`)                                                      |
| `invite_required`                        | No                                        | Require invite codes to create accounts (default: `true`)                                                                                                |
| `contact_email`                          | Yes                                       | Contact email published to relays/AppViews for abuse/security reports about your PDS                                                                     |
| `relays`                                 | No                                        | Relays to notify of new commits so they subscribe to your firehose (default: `https://bsky.network`)                                                     |
| `blob_upload_limit_megabytes`            | No                                        | Maximum size of a single blob upload, in megabytes (default: `100`)                                                                                       |
| `plc_url`                                | No                                        | DID resolution service (default: `https://plc.directory`)                                                                                                 |
| `app_view.url`, `app_view.did`           | No                                        | App View used by Bluesky clients connecting to your PDS (default: `https://api.bsky.app`, `did:web:api.bsky.app`)                                         |
| `report_service.url`, `report_service.did` | No                                      | Service moderation reports get forwarded to (default: `https://mod.bsky.app`, `did:plc:ar7c4by46qjdydhdevvrndac`)                                         |
| `privacy_policy_url`, `terms_of_service_url` | No                                    | Shown to users on the built-in account UI                                                                                                                 |
| `rate_limits.enabled`                    | No                                        | Enable built-in API rate limiting (default: `true`)                                                                                                       |
| `rate_limits.bypass_key`                 | No                                        | Shared secret; requests sending header `x-ratelimit-bypass: <key>` skip rate limiting                                                                     |
| `rate_limits.bypass_ips`                 | No                                        | IPs exempt from rate limiting. Exact-match only, no CIDR/subnet support despite the upstream name                                                         |
| `repo_imports.enabled`                   | No                                        | Allow importing a repo from elsewhere, e.g. migrating an existing account onto this PDS (default: `false`)                                                |
| `repo_imports.max_size_megabytes`        | No                                        | Cap the size of an imported repo, in megabytes (`0` = no cap)                                                                                             |
| `service_handle_domains`                 | No                                        | Domains under which users can self-serve a handle, e.g. `handle.mydomain.com` (default: `hostname`)                                                      |
| `oauth_trusted_clients`                  | No                                        | OAuth client IDs exempt from the consent screen                                                                                                           |
| `password_login`                         | No                                        | Let apps sign in with the account password. When off, only OAuth and app passwords work, and apps signed in with the account password are signed out (default: `false`) |
| `extra_management_page`                  | No                                        | Serve the `/account/manage` page for app passwords and signed-in apps (default: `false`)                                                                  |
| `recovery_did_key`                       | No                                        | Recommended. Public key added to users' DID, the paired private key can recover accounts on catastrophic data loss. [^recovery_did_key]                  |
| `gatekeeper.enabled`                     | No                                        | Recommended. Run [Gatekeeper](https://tangled.org/pds.dad/pds-gatekeeper) in front of your auth endpoints, enabling MFA, captcha, etc. (default: `true`) |
| `gatekeeper.captcha.enabled`             | No                                        | Add captcha to Gatekeeper (default: `false`)                                                                                                             |
| `gatekeeper.captcha.hcaptcha_site_key`   | If `gatekeeper.captcha.enabled` is `true` | Site Key from [hCaptcha](https://www.hcaptcha.com/)                                                                                                      |
| `gatekeeper.captcha.hcaptcha_secret_key` | If `gatekeeper.captcha.enabled` is `true` | Secret Key from [hCaptcha](https://www.hcaptcha.com/)                                                                                                    |
| `gatekeeper.only_migrations`             | No                                        | Disable account creations on Gatekeeper (default: `false`)                                                                                               |
| `debug`                                  | No                                        | Enable extra diagnostic logging (default: `false`)                                                                                                       |

[^recovery_did_key]: Can be generated using `goat key generate`, format `did:key:` expected, see [reference](https://atproto.com/guides/going-to-production#plc-key-management#plc-key-management)

## Ports

| Port       | Direction | Description                  |
| ---------- | --------- | ---------------------------- |
| `3000/tcp` | inbound   | HTTP (point your proxy here) |

HTTP is not exposed to the host by default as it is assumed that you will be using a HTTPS reverse proxy to access it (e.g. `http://{SLUG}-atproto-pds:3000`).

## Persistent data

The following paths are stored in `/data` and survive app restarts and updates:

| Path                | Contents     |
| ------------------- | ------------ |
| `/data/pds/`        | PDS storage  |
| `/data/blobs/`      | Blob storage |
| `/data/secrets.env` | Secrets      |

### Secrets (auto-generated)

On first start the app generates two secrets and saves them to `/data/secrets.env`:

- `PDS_JWT_SECRET`: signs all session tokens
- `PDS_PLC_ROTATION_KEY_K256_PRIVATE_KEY_HEX`: secp256k1 key used to rotate your DID document

## Environment variables (reference)

A couple of Gatekeeper settings aren't exposed yet:

| Variable                               | Notes |
| --------------------------------------- | ----- |
| `GATEKEEPER_CREATE_ACCOUNT_PER_SECOND`  |       |
| `GATEKEEPER_CREATE_ACCOUNT_BURST`       |       |

## First-time account creation

Users can create accounts via the built-in UI at `https://pds.mydomain.com/account`, they will be prompted for an invite code if `invite_required` is `true`.

### Generating invite codes

```sh
goat pds admin --admin-password YOUR_ADMIN_PASSWORD --pds-host https://pds.mydomain.com create-invites
# or
pdsadmin create-invite-code
# or
curl -X POST https://pds.mydomain.com/xrpc/com.atproto.server.createInviteCode \
  -u "admin:YOUR_ADMIN_PASSWORD" \
  -H "Content-Type: application/json" \
  -d '{"useCount": 1}'
```

### Creating accounts via CLI

`goat` and `pdsadmin` handle invite codes automatically. With `curl` you must supply one explicitly if `invite_required` is `true`:

```sh
goat pds admin --admin-password YOUR_ADMIN_PASSWORD --pds-host https://pds.mydomain.com account create --email you@example.com --handle you.pds.mydomain.com --password yourpassword
# or
pdsadmin account create you@example.com you.pds.mydomain.com
# or (if invite_required is true, set inviteCode; otherwise omit it)
curl -X POST https://pds.mydomain.com/xrpc/com.atproto.server.createAccount \
  -H "Content-Type: application/json" \
  -d '{
    "email": "you@example.com",
    "handle": "you.pds.mydomain.com",
    "password": "yourpassword",
    "inviteCode": "INVITE_CODE"
  }'
```

> [!NOTE]
> If you want to use [`pdsadmin`](https://github.com/bluesky-social/pds/blob/main/pdsadmin.sh),
> you will need to create a `/pds/pds.env` file (or override `PDS_ENV_FILE`) and set `export PDS_HOSTNAME=pds.mydomain.com` and `export PDS_ADMIN_PASSWORD=yourpassword` inside.

## Managing your account

Go to `https://<hostname>/account/manage` to create and revoke app passwords, and to see and sign out every app signed in to your account. You need to be signed in at `https://<hostname>/account` first.

## Custom domain as handle

To use `mydomain.com` as your handle instead of `you.pds.mydomain.com`, add a DNS TXT record:

```text
_atproto.mydomain.com  TXT  "did=did:plc:yourDIDhere"
```

Or serve your DID at `https://mydomain.com/.well-known/atproto-did` (plain text response).
