import { LIVE_URL } from '$app/env/private';
import { api } from '#lib/server/api.ts';
import { season } from '#lib/server/season.ts';
import { me } from '#lib/server/session.ts';
import { tags } from '#lib/server/tags.ts';

export async function load(event) {
	const [session, loaders, categories, wears] = await Promise.all([
		me(event),
		tags(event, 'loader'),
		tags(event, 'category'),
		season.get(event)
	]);
	const lists = { loaders, categories, season: wears, quic: !!LIVE_URL };
	if (!session) return { ...lists, user: null, owesCode: false };
	if ('mfa_required' in session) return { ...lists, user: null, owesCode: true };
	const { username, display_name, avatar_url, role } = session;
	// A page must open while notification is down; then the count is left out.
	const inbox = await api(event)
		.GET('/v1/me/notifications', { params: { query: { limit: 1 } } })
		.catch(() => undefined);
	return {
		...lists,
		user: { username, display_name, avatar_url, role },
		owesCode: false,
		unread: inbox?.data?.unread ?? 0
	};
}
