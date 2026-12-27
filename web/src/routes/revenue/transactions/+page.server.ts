import { api, ok } from '#lib/server/api.ts';
import { cancel } from '#lib/server/revenue.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/me/revenue', { params: { query: { cursor } } })
	);
	return { items, next: next_cursor };
}

export const actions = { cancel };
