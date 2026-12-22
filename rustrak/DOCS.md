# Rustrak

Self-hosted [Rustrak](https://github.com/rustrak/rustrak), a lightweight error tracker that speaks the Sentry protocol:
point any Sentry SDK at it by changing its DSN. Embedded SQLite, no external database.

The dashboard sits behind your OIDC provider; only the endpoints your SDKs send events to are public.

## Prerequisites

- A public hostname pointing at your Home Assistant (e.g. via Cloudflare tunnel, Nginx reverse proxy, etc.) with HTTPS in front.
- An OIDC provider with a client created for this instance (e.g. [Pocket ID](https://pocket-id.org)), redirect URI `https://<hostname>/oauth2/callback`.

## Configuration

| Option               | Required | Description                                                                                                      |
| -------------------- | -------- | ---------------------------------------------------------------------------------------------------------------- |
| `hostname`           | Yes      | Public hostname, e.g. `errors.mydomain.com`, no `https://` or trailing path, the add-on refuses to start otherwise |
| `oidc.issuer`        | Yes      | Your OIDC provider's issuer URL                                                                                  |
| `oidc.client_id`     | Yes      | OIDC client ID                                                                                                   |
| `oidc.client_secret` | Yes      | OIDC client secret                                                                                               |
| `oidc.provider_name` | No       | Display name on the login button                                                                                 |
| `admin.email`        | Yes      | Email of the Rustrak account, only read on first start                                                           |
| `admin.password`     | Yes      | Password of the Rustrak account, only read on first start                                                        |
| `debug`              | No       | Enable verbose diagnostic logging                                                                                |

Your OIDC provider must support standard auto-discovery.

## Ports

Only `3000/tcp` matters, point your reverse proxy/tunnel at it (e.g. `http://{SLUG}-rustrak:3000`). It's not exposed to the host by default.

## Persistent data

| Path                  | Contents                                                                                 |
| --------------------- | ---------------------------------------------------------------------------------------- |
| `/data/rustrak.db`    | SQLite database (projects, issues, events)                                               |
| `/data/sourcemaps`    | Uploaded source maps                                                                     |
| `/data/session_secret` | Rustrak login session key, generated once on first run, losing it just logs everyone out |
| `/data/cookie_secret` | OIDC login session key, generated once on first run, losing it just logs everyone out    |

## Sending events

Create a project in the dashboard and copy the DSN it shows into your Sentry SDK. Event, cron check-in and CORS preflight requests from SDKs work without the OIDC login.

## Signing in

After the OIDC login, Rustrak asks for the account set in `admin.email` and `admin.password`.

## Limitations

- **No source map uploads from CI**: `sentry-cli` uploads need the dashboard login, so they can't reach the add-on.
