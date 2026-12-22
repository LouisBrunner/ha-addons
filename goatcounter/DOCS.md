# GoatCounter

Self-hosted [GoatCounter](https://www.goatcounter.com), simple privacy-friendly web analytics:
single Go binary, embedded SQLite, no external database, no cookies for your visitors.

The dashboard sits behind your OIDC provider; only the tracking script and its endpoint are public.

## Prerequisites

- A public hostname pointing at your Home Assistant (e.g. via Cloudflare tunnel, Nginx reverse proxy, etc.) with HTTPS in front.
- An OIDC provider with a client created for this instance (e.g. [Pocket ID](https://pocket-id.org)), redirect URI `https://<hostname>/oauth2/callback`.

## Configuration

| Option               | Required | Description                                                                                                      |
| -------------------- | -------- | ---------------------------------------------------------------------------------------------------------------- |
| `hostname`           | Yes      | Public hostname, e.g. `stats.mydomain.com`, no `https://` or trailing path, the add-on refuses to start otherwise |
| `oidc.issuer`        | Yes      | Your OIDC provider's issuer URL                                                                                  |
| `oidc.client_id`     | Yes      | OIDC client ID                                                                                                   |
| `oidc.client_secret` | Yes      | OIDC client secret                                                                                               |
| `oidc.provider_name` | No       | Display name on the login button                                                                                 |
| `admin.email`        | Yes      | Email of the GoatCounter account, only read on first start                                                       |
| `admin.password`     | Yes      | Password of the GoatCounter account, only read on first start                                                    |
| `debug`              | No       | Enable verbose diagnostic logging                                                                                |

Your OIDC provider must support standard auto-discovery.

## Ports

Only `3000/tcp` matters, point your reverse proxy/tunnel at it (e.g. `http://{SLUG}-goatcounter:3000`). It's not exposed to the host by default.

## Persistent data

| Path                  | Contents                                                                                 |
| --------------------- | ---------------------------------------------------------------------------------------- |
| `/data/db.sqlite3`    | SQLite database (accounts, hits)                                                         |
| `/data/cookie_secret` | Login session signing key, generated once on first run, losing it just logs everyone out |

## Tracking your sites

Add this to every page you want to count:

```html
<script data-goatcounter="https://stats.mydomain.com/count" async src="https://stats.mydomain.com/count.js"></script>
```

`/count` and `/count.js` are the only URLs reachable without the OIDC login.

## Signing in

After the OIDC login, GoatCounter asks for the account set in `admin.email` and `admin.password`.
