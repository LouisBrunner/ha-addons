import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { httpLogger, type PDS } from "@atproto/pds";
import type { Request, Response } from "express";
import { isSameOrigin, listSignedInAccounts } from "./auth.ts";
import * as data from "./data.ts";
import type { DeviceAccount } from "./upstream.ts";
import * as view from "./view.ts";

const MAX_FORM_BYTES = 16 * 1024;
const MAX_APP_PASSWORDS = 50;

const STATIC_FILES = new Map([
	[
		"htmx.min.js",
		{
			type: "text/javascript",
			body: readFileSync(new URL("./htmx.min.js", import.meta.url)),
		},
	],
]);

const ATOMIC_CSS_HASH = createHash("sha256")
	.update(view.ATOMIC_CSS_TEXT, "utf8")
	.digest("base64");

const CSP = [
	"default-src 'none'",
	"script-src 'self'",
	`style-src 'sha256-${ATOMIC_CSS_HASH}'`,
	"connect-src 'self'",
	"form-action 'self'",
	"base-uri 'none'",
	"frame-ancestors 'none'",
].join("; ");

type Handler = (req: Request, res: Response) => Promise<void>;

type Outcome =
	| { section: "app-passwords"; notice?: view.AppPasswordsNotice }
	| { section: "sessions"; notice?: view.SessionsNotice };

const send = (res: Response, body: view.HTML): void => {
	res.set({
		"Content-Type": "text/html; charset=utf-8",
		"Cache-Control": "no-store",
		"Content-Security-Policy": CSP,
		"X-Content-Type-Options": "nosniff",
	});
	res.send(body.html);
};

const handle =
	(handler: Handler) =>
	(req: Request, res: Response): void => {
		handler(req, res).catch((err: unknown) => {
			httpLogger.error({ err }, "account management request failed");
			if (!res.headersSent) {
				res.status(500).send("Internal Server Error");
			}
		});
	};

const readForm = async (req: Request): Promise<URLSearchParams> => {
	const chunks: Buffer[] = [];
	let size = 0;
	for await (const chunk of req) {
		size += chunk.length;
		if (size > MAX_FORM_BYTES) {
			// The client may still be mid-write; leaving the socket open lets leftover bytes desync the
			// next request on a keep-alive connection.
			req.destroy();
			throw new Error("form body too large");
		}
		chunks.push(chunk);
	}
	return new URLSearchParams(Buffer.concat(chunks).toString("utf8"));
};

export const registerRoutes = (pds: PDS): void => {
	const provider = pds.ctx.oauthProvider;
	if (!provider) {
		throw new Error("account management requires the OAuth provider");
	}
	const origin = new URL(pds.ctx.cfg.service.publicUrl).origin;
	const app = pds.app;

	const findAccount = async (
		req: Request,
		res: Response,
	): Promise<DeviceAccount | undefined> => {
		const accounts = await listSignedInAccounts(provider, req, res);
		const found = accounts.find(
			({ account }) => account.did === req.params.did,
		);
		return found && !found.loginRequired ? found : undefined;
	};

	const mutate =
		(
			handler: (did: string, form: URLSearchParams) => Promise<Outcome>,
		): Handler =>
		async (req, res) => {
			if (!isSameOrigin(req, origin)) {
				res.status(403).send("Forbidden");
				return;
			}
			const isHTMX = req.get("HX-Request") === "true";
			const deviceAccount = await findAccount(req, res);
			if (!deviceAccount) {
				if (isHTMX) {
					res.set("HX-Redirect", view.accountPath(req.params.did)).send();
				} else {
					res.redirect(303, view.accountPath(req.params.did));
				}
				return;
			}
			const { account } = deviceAccount;
			const outcome = await handler(account.did, await readForm(req));
			const now = new Date();
			if (!isHTMX) {
				const [passwords, sessions] = await Promise.all([
					data.listAppPasswords(pds, account.did),
					data.listSessions(pds, provider, account.did),
				]);
				send(
					res,
					view.accountPage(account, passwords, sessions, now, {
						appPasswords:
							outcome.section === "app-passwords" ? outcome.notice : undefined,
						sessions:
							outcome.section === "sessions" ? outcome.notice : undefined,
					}),
				);
				return;
			}
			if (outcome.section === "app-passwords") {
				send(
					res,
					view.appPasswordsSection(
						account.did,
						await data.listAppPasswords(pds, account.did),
						outcome.notice,
					),
				);
				return;
			}
			send(
				res,
				view.sessionsSection(
					account.did,
					await data.listSessions(pds, provider, account.did),
					now,
					outcome.notice,
				),
			);
		};

	const createAppPassword = async (
		did: string,
		form: URLSearchParams,
	): Promise<view.AppPasswordsNotice> => {
		const name = form.get("name")?.trim() ?? "";
		if (name === "" || [...name].length > view.MAX_APP_PASSWORD_NAME_LENGTH) {
			return {
				error: `The name must be between 1 and ${view.MAX_APP_PASSWORD_NAME_LENGTH} characters.`,
			};
		}
		if (
			!(await data.verifyAccountPassword(pds, did, form.get("password") ?? ""))
		) {
			return { error: "Wrong account password." };
		}
		const passwords = await data.listAppPasswords(pds, did);
		if (passwords.length >= MAX_APP_PASSWORDS) {
			return {
				error: `You can't have more than ${MAX_APP_PASSWORDS} app passwords.`,
			};
		}
		const exists = { error: `"${name}" already exists.` };
		if (passwords.some((password) => password.name === name)) {
			return exists;
		}
		try {
			const created = await data.createAppPassword(
				pds,
				did,
				name,
				form.get("privileged") === "1",
			);
			return { created };
		} catch (err) {
			const current = await data.listAppPasswords(pds, did);
			if (current.some((password) => password.name === name)) {
				return exists;
			}
			throw err;
		}
	};

	app.get("/manage/static/:file", (req, res) => {
		const file = STATIC_FILES.get(req.params.file);
		if (!file) {
			res.status(404).send("Not Found");
			return;
		}
		res
			.set({
				"Content-Type": file.type,
				"Cache-Control": "public, max-age=3600",
			})
			.send(file.body);
	});

	app.get(
		"/manage",
		handle(async (req, res) => {
			const accounts = await listSignedInAccounts(provider, req, res);
			if (accounts.length === 0) {
				send(res, view.signInPage());
				return;
			}
			if (accounts.length === 1 && !accounts[0].loginRequired) {
				res.redirect(view.accountPath(accounts[0].account.did));
				return;
			}
			send(res, view.pickerPage(accounts));
		}),
	);

	app.get(
		"/manage/:did",
		handle(async (req, res) => {
			const deviceAccount = await findAccount(req, res);
			if (!deviceAccount) {
				send(res, view.signInPage());
				return;
			}
			const { did } = deviceAccount.account;
			const [passwords, sessions] = await Promise.all([
				data.listAppPasswords(pds, did),
				data.listSessions(pds, provider, did),
			]);
			send(
				res,
				view.accountPage(
					deviceAccount.account,
					passwords,
					sessions,
					new Date(),
				),
			);
		}),
	);

	app.post(
		"/manage/:did/app-passwords",
		handle(
			mutate(async (did, form) => ({
				section: "app-passwords",
				notice: await createAppPassword(did, form),
			})),
		),
	);

	app.post(
		"/manage/:did/app-passwords/revoke",
		handle(
			mutate(async (did, form) => {
				await data.revokeAppPassword(pds, did, form.get("name") ?? "");
				return { section: "app-passwords" };
			}),
		),
	);

	app.post(
		"/manage/:did/sessions/revoke",
		handle(
			mutate(async (did, form) => {
				const id = form.get("id") ?? "";
				let revoked: boolean;
				if (form.get("kind") === "oauth") {
					revoked = await data.revokeOAuthSession(pds, did, id);
				} else {
					revoked = await data.revokeLegacySession(pds, did, id);
				}
				if (!revoked) {
					return {
						section: "sessions",
						notice: { error: "That app was already signed out." },
					};
				}
				return { section: "sessions" };
			}),
		),
	);
};
