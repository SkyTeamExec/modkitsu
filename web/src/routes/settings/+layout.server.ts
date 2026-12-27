import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	const { username, display_name, avatar_url, role, mfa_enabled, rename_after } = await signedIn(event);
	return { account: { username, display_name, avatar_url, role, mfa_enabled: !!mfa_enabled, rename_after } };
}
