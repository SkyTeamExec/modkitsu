import { api } from '#lib/server/api.ts';
import { me } from '#lib/server/session.ts';
import { error } from '@sveltejs/kit';

export async function load(event) {
	const session = await me(event);
	const user = session && !('mfa_required' in session) ? session : null;
	const q = event.url.searchParams.get('q') ?? '';
	const mine = !!user && event.url.searchParams.get('mine') === 'true';
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { data, response } = await api(event).GET('/v1/listings', {
		params: { query: { q: q || undefined, mine: mine || undefined, cursor } }
	});
	if (!data && response.status !== 404) error(503, 'Service unavailable');
	return {
		closed: !data,
		q,
		mine,
		signedIn: !!user,
		csrf: user?.csrf_token ?? '',
		items: data?.items ?? [],
		next: data?.next_cursor ?? null
	};
}
