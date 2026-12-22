import type { DeviceSession } from "./auth.ts";
import type { AppPassword, Session } from "./data.ts";
import type { DeviceAccount } from "./upstream.ts";

export type HTML = { html: string };
type Value = HTML | HTML[] | string | number | boolean | null | undefined;

const escapeHTML = (value: string): string =>
	value.replace(/[&<>"']/g, (char) => `&#${char.charCodeAt(0)};`);

const render = (value: Value): string => {
	if (value === null || value === undefined || value === false) {
		return "";
	}
	if (Array.isArray(value)) {
		return value.map(render).join("");
	}
	if (typeof value === "object") {
		return value.html;
	}
	return escapeHTML(String(value));
};

export const html = (
	strings: TemplateStringsArray,
	...values: Value[]
): HTML => ({
	html: strings.reduce(
		(out, str, i) => out + str + (i < values.length ? render(values[i]) : ""),
		"",
	),
});

const formatDate = (date: Date): string =>
	`${date.toISOString().slice(0, 16).replace("T", " ")} UTC`;

const accountLabel = (account: DeviceAccount["account"]): string =>
	account.handle ?? account.did;

const PUBLIC_PATH = "/account/manage";

export const MAX_APP_PASSWORD_NAME_LENGTH = 64;

export const accountPath = (did: string): string =>
	`${PUBLIC_PATH}/${encodeURIComponent(did)}`;

// One declaration per class, composed directly on elements instead of bundling them into
// component classes, so the CSP can allow this exact stylesheet by hash instead of 'unsafe-inline'.
export const ATOMIC_CSS_TEXT = `:root {
  color-scheme: light dark;
  --fg: #1b1f24;
  --muted: #5b6570;
  --bg: #f6f7f9;
  --card: #ffffff;
  --border: #d9dde3;
  --accent: #1463ff;
  --danger: #d62839;
}
@media (prefers-color-scheme: dark) {
  :root {
    --fg: #e8ebef;
    --muted: #9aa4af;
    --bg: #0f1216;
    --card: #181c22;
    --border: #2a3038;
    --accent: #5b8cff;
    --danger: #ff5c6c;
  }
}
* { box-sizing: border-box; }
body { margin: 0; background: var(--bg); color: var(--fg); font: 15px/1.5 system-ui, sans-serif; }
.flex { display: flex; }
.inline-flex { display: inline-flex; }
.inline-block { display: inline-block; }
.flex-wrap { flex-wrap: wrap; }
.items-center { align-items: center; }
.justify-between { justify-content: space-between; }
.gap-2 { gap: 8px; }
.gap-3 { gap: 12px; }
.grow { flex-grow: 1; }
.basis-180 { flex-basis: 180px; }
.min-w-0 { min-width: 0; }
.mx-auto { margin-inline: auto; }
.max-w-760 { max-width: 760px; }
.list-none { list-style: none; }
.m-0 { margin: 0; }
.my-1 { margin: 4px 0; }
.mb-1 { margin-bottom: 4px; }
.mb-3 { margin-bottom: 12px; }
.mt-6 { margin-top: 24px; }
.ml-2 { margin-left: 8px; }
.p-0 { padding: 0; }
.p-4 { padding: 16px; }
.pt-6 { padding-top: 24px; }
.pb-16 { padding-bottom: 64px; }
.px-2 { padding-inline: 8px; }
.px-3 { padding-inline: 12px; }
.px-4 { padding-inline: 16px; }
.py-1 { padding-block: 4px; }
.py-2 { padding-block: 8px; }
.border { border: 1px solid var(--border); }
.border-t { border-top: 1px solid var(--border); }
.border-0 { border: 0; }
.border-accent { border-color: var(--accent); }
.border-danger { border-color: var(--danger); }
.rounded { border-radius: 8px; }
.rounded-lg { border-radius: 12px; }
.rounded-full { border-radius: 999px; }
.bg-card { background: var(--card); }
.bg-page { background: var(--bg); }
.bg-accent { background: var(--accent); }
.bg-transparent { background: transparent; }
.text-lg { font-size: 1.6rem; }
.text-md { font-size: 1.15rem; }
.text-sm { font-size: 0.85rem; }
.text-xs { font-size: 0.75rem; }
.text-code { font-size: 1.1rem; }
.text-fg { color: var(--fg); }
.text-muted { color: var(--muted); }
.text-danger { color: var(--danger); }
.text-white { color: #fff; }
.text-accent { color: var(--accent); }
.font-inherit { font: inherit; }
.no-underline { text-decoration: none; }
.break-anywhere { overflow-wrap: anywhere; }
.select-all { user-select: all; }
.cursor-pointer { cursor: pointer; }
.opacity-55 { opacity: 0.55; }
.opacity-60 { opacity: 0.6; }
.htmx-request button { opacity: 0.6; }`;

const ATOMIC_CSS: HTML = { html: ATOMIC_CSS_TEXT };

const layout = (title: string, body: HTML): HTML => html`<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <meta name="htmx-config" content='{"includeIndicatorStyles":false,"allowEval":false}' />
    <title>${title}</title>
    <style>${ATOMIC_CSS}</style>
    <script src="${PUBLIC_PATH}/static/htmx.min.js" defer></script>
  </head>
  <body>
    <main class="mx-auto max-w-760 pt-6 px-4 pb-16">${body}</main>
  </body>
</html>`;

export const signInPage = (): HTML =>
	layout(
		"Sign in",
		html`<h1 class="m-0 mb-1 text-lg break-anywhere">Account management</h1>
      <p>You need to be signed in to manage your account.</p>
      <p><a class="inline-block py-2 px-4 rounded bg-accent text-white no-underline" href="/account">Sign in</a></p>
      <p class="text-sm text-muted break-anywhere">Come back to this page once you are signed in.</p>`,
	);

export const pickerPage = (accounts: DeviceSession[]): HTML =>
	layout(
		"Choose an account",
		html`<h1 class="m-0 mb-1 text-lg break-anywhere">Choose an account</h1>
      <ul class="list-none m-0 p-0">
        ${accounts.map(
					({ account, loginRequired }) => html`<li>
            <a class="text-accent" href="${loginRequired ? "/account" : accountPath(account.did)}">${accountLabel(account)}</a>
            ${loginRequired && html`<span class="ml-2 text-sm text-muted">Signed out, sign in again</span>`}
          </li>`,
				)}
      </ul>`,
	);

export type AppPasswordsNotice = {
	error?: string;
	created?: { name: string; password: string };
};

export type SessionsNotice = { error?: string };

export type Notices = {
	appPasswords?: AppPasswordsNotice;
	sessions?: SessionsNotice;
};

const errorNotice = (error: string | undefined): HTML | undefined =>
	error === undefined
		? undefined
		: html`<p class="mb-3 py-2 px-3 border border-danger rounded text-danger">${error}</p>`;

export const appPasswordsSection = (
	did: string,
	passwords: AppPassword[],
	notice?: AppPasswordsNotice,
): HTML => html`<section id="app-passwords" class="mt-6 p-4 bg-card border rounded-lg">
  <h2 class="m-0 mb-3 text-md">App passwords</h2>
  ${errorNotice(notice?.error)}
  ${
		notice?.created &&
		html`<div class="mb-3 py-2 px-3 border border-accent rounded">
      <p class="my-1">Here is the password for <strong>${notice.created.name}</strong>. It won't be shown again.</p>
      <p class="my-1"><code class="text-code select-all">${notice.created.password}</code></p>
    </div>`
	}
  <form class="mb-3 flex flex-wrap gap-2 items-center" method="post" action="${accountPath(did)}/app-passwords"
    hx-post="${accountPath(did)}/app-passwords" hx-target="#app-passwords" hx-swap="outerHTML">
    <input class="grow basis-180 py-2 px-3 border rounded bg-page text-fg font-inherit" name="name" required maxlength="${MAX_APP_PASSWORD_NAME_LENGTH}" placeholder="Name, e.g. Graysky" aria-label="Name" />
    <input class="grow basis-180 py-2 px-3 border rounded bg-page text-fg font-inherit" name="password" type="password" required autocomplete="current-password" placeholder="Your account password" aria-label="Your account password" />
    <label><input type="checkbox" name="privileged" value="1" /> Allow access to direct messages</label>
    <button class="inline-block py-2 px-4 border-0 rounded bg-accent text-white cursor-pointer font-inherit" type="submit">Create</button>
  </form>
  ${passwords.length === 0 && html`<p class="text-sm text-muted break-anywhere">No app passwords.</p>`}
  <ul class="list-none m-0 p-0">
    ${passwords.map(
			(
				password,
			) => html`<li class="flex gap-3 items-center justify-between py-2 border-t">
        <div class="min-w-0">
          <strong>${password.name}</strong>
          ${password.privileged && html`<span class="ml-2 py-1 px-2 border rounded-full text-muted text-xs">DMs</span>`}
          <div class="text-sm text-muted break-anywhere">Created ${formatDate(new Date(password.createdAt))}</div>
        </div>
        <form method="post" action="${accountPath(did)}/app-passwords/revoke"
          hx-post="${accountPath(did)}/app-passwords/revoke" hx-target="#app-passwords" hx-swap="outerHTML"
          hx-confirm="Revoke ${password.name}? Apps using it will be signed out.">
          <input type="hidden" name="name" value="${password.name}" />
          <button class="inline-block py-2 px-4 border border-danger rounded bg-transparent text-danger cursor-pointer font-inherit" type="submit">Revoke</button>
        </form>
      </li>`,
		)}
  </ul>
</section>`;

export const sessionsSection = (
	did: string,
	sessions: Session[],
	now: Date,
	notice?: SessionsNotice,
): HTML => html`<section id="sessions" class="mt-6 p-4 bg-card border rounded-lg">
  <h2 class="m-0 mb-3 text-md">Signed-in apps</h2>
  ${errorNotice(notice?.error)}
  ${sessions.length === 0 && html`<p class="text-sm text-muted break-anywhere">No apps are signed in.</p>`}
  <ul class="list-none m-0 p-0">
    ${sessions.map((session) => {
			const expired = session.expiresAt.getTime() < now.getTime();
			return html`<li class="flex gap-3 items-center justify-between py-2 border-t${expired ? " opacity-55" : ""}">
        <div class="min-w-0">
          <strong>${session.name}</strong>
          <span class="ml-2 py-1 px-2 border rounded-full text-muted text-xs">${session.kind === "oauth" ? "OAuth" : "Password"}</span>
          <div class="text-sm text-muted break-anywhere">${session.detail}</div>
          <div class="text-sm text-muted break-anywhere">
            ${session.createdAt && `Signed in ${formatDate(session.createdAt)} · `}
            ${session.lastUsedAt && `Last refreshed ${formatDate(session.lastUsedAt)} · `}
            ${expired ? "Expired" : "Expires"} ${formatDate(session.expiresAt)}
          </div>
        </div>
        <form method="post" action="${accountPath(did)}/sessions/revoke"
          hx-post="${accountPath(did)}/sessions/revoke" hx-target="#sessions" hx-swap="outerHTML"
          hx-confirm="Sign ${session.name} out?">
          <input type="hidden" name="kind" value="${session.kind}" />
          <input type="hidden" name="id" value="${session.id}" />
          <button class="inline-block py-2 px-4 border border-danger rounded bg-transparent text-danger cursor-pointer font-inherit" type="submit">Revoke</button>
        </form>
      </li>`;
		})}
  </ul>
</section>`;

export const accountPage = (
	account: DeviceAccount["account"],
	passwords: AppPassword[],
	sessions: Session[],
	now: Date,
	notices: Notices = {},
): HTML =>
	layout(
		"Account management",
		html`<h1 class="m-0 mb-1 text-lg break-anywhere">${accountLabel(account)}</h1>
      <p class="text-sm text-muted break-anywhere">${account.did} · <a class="text-accent" href="/account">Account settings</a></p>
      ${appPasswordsSection(account.did, passwords, notices.appPasswords)}
      ${sessionsSection(account.did, sessions, now, notices.sessions)}`,
	);
