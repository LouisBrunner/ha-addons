import type { PDS } from "@atproto/pds";
import { patchCreateSession, patchRotateRefreshToken } from "./patches.ts";

const DISABLED = {
	status: 401,
	error: "AuthenticationRequired",
	message:
		"Signing in with the account password is disabled on this server. Use an app password or sign in with OAuth.",
};

export const disablePasswordLogin = async (pds: PDS): Promise<void> => {
	const { accountManager } = pds.ctx;
	const { db } = accountManager.db;

	await db
		.deleteFrom("refresh_token")
		.where("appPasswordName", "is", null)
		.execute();

	patchCreateSession(
		accountManager,
		(createSession) => async (did, appPassword, isSoftDeleted) => {
			if (appPassword === null) {
				throw DISABLED;
			}
			return createSession(did, appPassword, isSoftDeleted);
		},
	);

	patchRotateRefreshToken(
		accountManager,
		(rotateRefreshToken) => async (id) => {
			const token = await db
				.selectFrom("refresh_token")
				.select("appPasswordName")
				.where("id", "=", id)
				.executeTakeFirst();
			if (!token?.appPasswordName) {
				return null;
			}
			return rotateRefreshToken(id);
		},
	);
};
