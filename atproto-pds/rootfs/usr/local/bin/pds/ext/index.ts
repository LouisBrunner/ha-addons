import { disablePasswordLogin } from "./password-login.ts";
import { patchStart } from "./patches.ts";
import { registerRoutes } from "./routes.ts";

patchStart(async (pds) => {
	if (process.env.PDS_EXT_PASSWORD_LOGIN === "false") {
		await disablePasswordLogin(pds);
	}
	if (process.env.PDS_EXT_MANAGEMENT_PAGE === "true") {
		registerRoutes(pds);
	}
});
