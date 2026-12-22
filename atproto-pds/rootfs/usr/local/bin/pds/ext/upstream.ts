// Everything here is derived from @atproto/pds/@atproto/oauth-provider internals rather than
// their public API, so it's the first thing to re-check after bumping either package.
import type { PDS } from "@atproto/pds";

export type Provider = NonNullable<PDS["ctx"]["oauthProvider"]>;
export type AccountManager = PDS["ctx"]["accountManager"];
export type DeviceAccount = Awaited<
	ReturnType<Provider["accountManager"]["listDeviceAccounts"]>
>[number];
export type TokenManager = Provider["tokenManager"];
export type TokenInfo = Awaited<
	ReturnType<TokenManager["listAccountTokens"]>
>[number];
export type DID = Parameters<TokenManager["listAccountTokens"]>[0];
export type Client =
	Awaited<ReturnType<Provider["clientManager"]["loadClients"]>> extends Map<
		unknown,
		infer C
	>
		? C
		: never;

// Mirrors oauth-provider's constants.ts and OAuthProvider#validateRefreshGrant.
export const DAY_MS = 24 * 60 * 60 * 1000;
export const WEEK_MS = 7 * DAY_MS;
export const YEAR_MS = 365.25 * DAY_MS;
export const MONTH_MS = YEAR_MS / 12;
