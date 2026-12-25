import { api, ok } from '#lib/server/api.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const revenue = await ok(api(event).GET('/v1/me/revenue', { params: { query: { cursor } } }));
	return {
		balance: revenue.balance_micros,
		payouts: revenue.payouts_enabled,
		items: revenue.items,
		next: revenue.next_cursor
	};
}
