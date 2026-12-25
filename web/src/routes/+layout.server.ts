import { me } from '#lib/server/session.ts';

export async function load(event) {
	const session = await me(event);
	if (!session) return { user: null, owesCode: false };
	if ('mfa_required' in session) return { user: null, owesCode: true };
	const { username, role } = session;
	return { user: { username, role }, owesCode: false };
}
