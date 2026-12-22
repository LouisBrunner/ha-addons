import type { PDS } from "@atproto/pds";
import {
	type Client,
	type DID,
	MONTH_MS,
	type Provider,
	type TokenInfo,
	type TokenManager,
	WEEK_MS,
	YEAR_MS,
} from "./upstream.ts";

export type AppPassword = {
	name: string;
	createdAt: string;
	privileged: boolean;
};

export type Session = {
	kind: "oauth" | "legacy";
	id: string;
	name: string;
	detail: string;
	createdAt: Date | null;
	lastUsedAt: Date | null;
	expiresAt: Date;
};

export const listAppPasswords = (
	pds: PDS,
	did: string,
): Promise<AppPassword[]> =>
	pds.ctx.accountManager.listAppPasswords(did as DID);

export const verifyAccountPassword = (
	pds: PDS,
	did: string,
	password: string,
): Promise<boolean> =>
	pds.ctx.accountManager.verifyAccountPassword(did as DID, password);

export const createAppPassword = (
	pds: PDS,
	did: string,
	name: string,
	privileged: boolean,
) => pds.ctx.accountManager.createAppPassword(did as DID, name, privileged);

export const revokeAppPassword = (
	pds: PDS,
	did: string,
	name: string,
): Promise<void> => pds.ctx.accountManager.revokeAppPassword(did as DID, name);

const oauthExpiry = (info: TokenInfo, client: Client | undefined): Date => {
	if (info.currentRefreshToken === null) {
		return info.data.expiresAt;
	}
	const confidential =
		info.data.clientAuth.method !== "none" ||
		client?.info.isFirstParty === true;
	let sessionLifetimeMS = 2 * WEEK_MS;
	let refreshLifetimeMS = 2 * WEEK_MS;
	if (confidential) {
		sessionLifetimeMS = 2 * YEAR_MS;
		refreshLifetimeMS = 3 * MONTH_MS;
	}
	return new Date(
		Math.min(
			info.data.createdAt.getTime() + sessionLifetimeMS,
			info.data.updatedAt.getTime() + refreshLifetimeMS,
		),
	);
};

// Same rule as oauth-provider-ui's ClientName: only trusted clients get to pick their name.
const clientLabel = (clientID: string, client: Client | undefined): string => {
	if (client?.info.isTrusted && client.metadata.client_name) {
		return client.metadata.client_name;
	}
	const url = URL.parse(clientID);
	if (url?.protocol === "http:") {
		return "An application on your device";
	}
	return url?.host ?? clientID;
};

const listOAuthSessions = async (
	pds: PDS,
	provider: Provider,
	did: string,
): Promise<Session[]> => {
	// TokenManager#listAccountTokens hides sessions whose current access token expired, i.e. idle for over an hour.
	const store = (
		provider.tokenManager as unknown as {
			store: Pick<TokenManager, "listAccountTokens">;
		}
	).store;
	const [tokens, rows] = await Promise.all([
		store.listAccountTokens(did as DID),
		pds.ctx.accountManager.db.db
			.selectFrom("token")
			.select(["id", "tokenId"])
			.where("did", "=", did)
			.execute(),
	]);
	// tokenId changes on every refresh, the row id doesn't.
	const rowIDs = new Map(rows.map((row) => [row.tokenId as string, row.id]));
	const clients = await provider.clientManager.loadClients(
		tokens.map((info) => info.data.clientId),
		{ onError: () => undefined },
	);
	return tokens.flatMap((info): Session[] => {
		const rowID = rowIDs.get(info.id);
		if (info.account.did !== did || rowID === undefined) {
			return [];
		}
		const client = clients.get(info.data.clientId);
		return [
			{
				kind: "oauth",
				id: String(rowID),
				name: clientLabel(info.data.clientId, client),
				detail: `${info.data.clientId} · ${info.data.scope ?? info.data.parameters.scope ?? ""}`,
				createdAt: info.data.createdAt,
				lastUsedAt: info.data.updatedAt,
				expiresAt: oauthExpiry(info, client),
			},
		];
	});
};

const listLegacySessions = async (
	pds: PDS,
	did: string,
): Promise<Session[]> => {
	const rows = await pds.ctx.accountManager.db.db
		.selectFrom("refresh_token")
		.selectAll()
		.where("did", "=", did)
		.where("nextId", "is", null)
		.execute();
	return rows.map((row) => ({
		kind: "legacy",
		id: row.id,
		name: row.appPasswordName ?? "Account password",
		detail:
			row.appPasswordName === null
				? "Signed in with your main password"
				: "Signed in with an app password",
		createdAt: null,
		lastUsedAt: null,
		expiresAt: new Date(row.expiresAt),
	}));
};

export const listSessions = async (
	pds: PDS,
	provider: Provider,
	did: string,
): Promise<Session[]> => {
	const sessions = [
		...(await listOAuthSessions(pds, provider, did)),
		...(await listLegacySessions(pds, did)),
	];
	return sessions.sort((a, b) => b.expiresAt.getTime() - a.expiresAt.getTime());
};

export const revokeOAuthSession = (
	pds: PDS,
	did: string,
	id: string,
): Promise<boolean> => {
	const rowID = Number(id);
	if (!Number.isSafeInteger(rowID)) {
		return Promise.resolve(false);
	}
	return pds.ctx.accountManager.db.transaction(async (txn) => {
		// Cascades to used_refresh_token, like OAuthStore#deleteToken.
		const deleted = await txn.db
			.deleteFrom("token")
			.where("did", "=", did)
			.where("id", "=", rowID)
			.returning("clientId")
			.execute();
		if (deleted.length === 0) {
			return false;
		}
		// Keep the authorized_client row (so it still shows the app was authorized at some point), but
		// clear its scopes so a confidential client can't silently reuse the old consent.
		await txn.db
			.updateTable("authorized_client")
			.set({ data: JSON.stringify({ authorizedScopes: [] }) })
			.where("did", "=", did)
			.where("clientId", "=", deleted[0].clientId)
			.execute();
		return true;
	});
};

export const revokeLegacySession = (
	pds: PDS,
	did: string,
	id: string,
): Promise<boolean> =>
	pds.ctx.accountManager.db.transaction(async (txn) => {
		// Refreshing links the old token to its successor via nextId, and the old one stays usable for a grace
		// period, so revoke the whole chain in both directions.
		const ids = new Set([id]);
		let frontier = [id];
		while (frontier.length > 0) {
			const linked = await txn.db
				.selectFrom("refresh_token")
				.select(["id", "nextId"])
				.where("did", "=", did)
				.where((eb) =>
					eb.or([eb("id", "in", frontier), eb("nextId", "in", frontier)]),
				)
				.execute();
			frontier = linked
				.flatMap((row) => [row.id, row.nextId])
				.filter(
					(linkedID): linkedID is string =>
						linkedID !== null && !ids.has(linkedID),
				);
			for (const linkedID of frontier) {
				ids.add(linkedID);
			}
		}
		const [result] = await txn.db
			.deleteFrom("refresh_token")
			.where("did", "=", did)
			.where("id", "in", [...ids])
			.execute();
		return result.numDeletedRows > 0n;
	});
