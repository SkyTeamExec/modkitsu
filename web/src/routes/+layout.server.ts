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
	const lists = { loaders, categories, season: wears };
	if (!session) return { ...lists, user: null, owesCode: false };
	if ('mfa_required' in session) return { ...lists, user: null, owesCode: true };
	const { username, display_name, avatar_url, role } = session;
	// A page must open while notification is down; then the count is left out.
	const [inbox, friends] = await Promise.all([
		api(event)
			.GET('/v1/me/notifications', { params: { query: { limit: 6 } } })
			.catch(() => undefined),
		api(event)
			.GET('/v1/me/friends')
			.catch(() => undefined)
	]);
	return {
		...lists,
		user: { username, display_name, avatar_url, role },
		owesCode: false,
		unread: inbox?.data?.unread ?? 0,
		latest: inbox?.data?.items ?? [],
		friendsOnline: friends?.data?.items.filter((f) => f.online).length ?? 0
	};
}
