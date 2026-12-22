# Changelog

## 0.0.5

- Add automatic untethered blob cleanup
- Add `/account/manage` page for app passwords and all signed-in apps
- Add `password_login` option to turn off account-password sign-in
- Add `extra_management_page` option to turn on the `/account/manage` page
- Redact cookies from PDS request logs
- Remove `customize`/`customize.caddyfile_filename` (custom Caddyfile snippet injection)
- Validate `hostname` and `recovery_did_key` against their expected formats
- Stop logging the full add-on configuration on startup
- Expose `contact_email` (required)
- Expose `relays`, `blob_upload_limit_megabytes`, `plc_url`, `app_view`, `report_service`, `privacy_policy_url`, `terms_of_service_url`, `rate_limits`, `repo_imports`, `service_handle_domains`, and `oauth_trusted_clients`

## 0.0.4

Restrict `/data/secrets.env` to `chmod 600` (was created with default/world-readable permissions).

## 0.0.3

Mask `smtp_url` and `gatekeeper.captcha.hcaptcha_secret_key` in the UI/logs by typing them as `password` (they carry credentials).

## 0.0.2

Fix startup failures on a fresh install.

## 0.0.1

- Based on `ghcr.io/bluesky-social/pds:0.4.5009` and `tangled.org/pds.dad/pds-gatekeeper`
- Auto-generates `PDS_JWT_SECRET` and `PDS_PLC_ROTATION_KEY_K256_PRIVATE_KEY_HEX` on first run and persists them to `/data/secrets.env`
- Supports most options of both images and custom Caddy configuration
