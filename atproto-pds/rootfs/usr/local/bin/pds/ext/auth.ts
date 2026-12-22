import type { Request, Response } from "express";
import type { DeviceAccount, Provider } from "./upstream.ts";

// Mirrors oauth-provider's own ActiveDeviceSession shape (create-account-page-middleware.ts):
// every account signed into this browser, tagged with whether it needs a fresh login, same as
// the stock /account page. We use loginRequired to gate access (unlike stock, which only uses
// it as a UI hint) since this page can create app passwords and revoke sessions.
export type DeviceSession = DeviceAccount & { loginRequired: boolean };

export const listSignedInAccounts = async (
	provider: Provider,
	req: Request,
	res: Response,
): Promise<DeviceSession[]> => {
	if (!(await provider.deviceManager.hasSession(req))) {
		return [];
	}
	const { deviceId } = await provider.deviceManager.load(req, res);
	const accounts = await provider.accountManager.listDeviceAccounts(deviceId);
	return accounts.map((account) => ({
		...account,
		loginRequired: provider.checkLoginRequired(account),
	}));
};

export const isSameOrigin = (req: Request, origin: string): boolean => {
	const fetchSite = req.get("sec-fetch-site");
	return (
		req.get("origin") === origin &&
		(fetchSite === undefined || fetchSite === "same-origin")
	);
};
