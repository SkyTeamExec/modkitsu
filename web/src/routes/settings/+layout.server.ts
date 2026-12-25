import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	const { username, display_name, role, mfa_enabled } = await signedIn(event);
	return { account: { username, display_name, role, mfa_enabled: !!mfa_enabled } };
}
