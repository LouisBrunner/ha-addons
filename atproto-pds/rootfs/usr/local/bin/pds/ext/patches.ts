// Every place we monkey-patch @atproto/pds/@atproto/oauth-provider behavior, so a dependency
// bump review only has to check this one file for broken assumptions about their internals.
import { PDS } from "@atproto/pds";
import type { AccountManager } from "./upstream.ts";

// PDS.prototype.start is the only hook point available to run setup code once the PDS
// (and its OAuth provider, routes, etc.) has been constructed but before it starts serving.
export const patchStart = (setup: (pds: PDS) => void | Promise<void>): void => {
	const start = PDS.prototype.start;
	PDS.prototype.start = async function (this: PDS) {
		await setup(this);
		return start.call(this);
	};
};

const patchMethod = <T extends object, K extends keyof T>(
	obj: T,
	key: K,
	wrap: (original: T[K]) => T[K],
): void => {
	const original = obj[key];
	obj[key] =
		typeof original === "function"
			? wrap(original.bind(obj) as T[K])
			: wrap(original);
};

export const patchCreateSession = (
	accountManager: AccountManager,
	wrap: (
		original: AccountManager["createSession"],
	) => AccountManager["createSession"],
): void => patchMethod(accountManager, "createSession", wrap);

export const patchRotateRefreshToken = (
	accountManager: AccountManager,
	wrap: (
		original: AccountManager["rotateRefreshToken"],
	) => AccountManager["rotateRefreshToken"],
): void => patchMethod(accountManager, "rotateRefreshToken", wrap);
