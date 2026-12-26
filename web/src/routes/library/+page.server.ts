import { api, ok } from '#lib/server/api.ts';
import { byIds, cards } from '#lib/server/cards.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/me/follows', { params: { query: { cursor, limit: 20 } } })
	);
	const found = await byIds(
		event,
		items.map((i) => i.project_id)
	);
	return {
		projects: await cards(event, found),
		// Hidden or deleted since, or catalog did not answer.
		missing: items.length - found.length,
		next: next_cursor
	};
}
