import { api } from '#lib/server/api.ts';
import { me } from '#lib/server/session.ts';
import { error } from '@sveltejs/kit';

export async function load(event) {
	const session = await me(event);
	const user = session && !('mfa_required' in session) ? session : null;
	const q = event.url.searchParams.get('q') ?? '';
	const mine = !!user && event.url.searchParams.get('mine') === 'true';
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const wanted = event.url.searchParams.get('accounts');
	const accounts = wanted === 'any' || wanted === 'microsoft' ? wanted : undefined;
	const [{ data, response }, play] = await Promise.all([
		api(event).GET('/v1/listings', {
			params: { query: { q: q || undefined, mine: mine || undefined, cursor } }
		}),
		// The second page of the others and what somebody listed do not need them.
		mine || cursor
			? undefined
			: api(event).GET('/v1/play', { params: { query: { q: q || undefined, accounts } } })
	]);
	if (!data && response.status !== 404) error(503, 'Service unavailable');
	if (play && !play.data && play.response.status !== 404) error(503, 'Service unavailable');
	return {
		closed: !data && !play?.data,
		listed: !!data,
		topic: 'servers',
		play: play?.data?.items ?? null,
		accounts: accounts ?? '',
		q,
		mine,
		signedIn: !!user,
		csrf: user?.csrf_token ?? '',
		items: data?.items ?? [],
		next: data?.next_cursor ?? null
	};
}
