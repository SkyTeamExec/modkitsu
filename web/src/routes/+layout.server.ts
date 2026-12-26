import { api } from '#lib/server/api.ts';
import { me } from '#lib/server/session.ts';

export async function load(event) {
	const session = await me(event);
	if (!session) return { user: null, owesCode: false };
	if ('mfa_required' in session) return { user: null, owesCode: true };
	const { username, display_name, avatar_url, role } = session;
	// A page must open while notification is down; then the count is left out.
	const inbox = await api(event)
		.GET('/v1/me/notifications', { params: { query: { limit: 1 } } })
		.catch(() => undefined);
	return {
		user: { username, display_name, avatar_url, role },
		owesCode: false,
		unread: inbox?.data?.unread ?? 0
	};
}
