import { api, ok } from '#lib/server/api.ts';
import { followed } from '#lib/server/names.ts';
import { listed } from '#lib/server/projects.ts';
import { signedIn } from '#lib/server/session.ts';

export async function load(event) {
	await signedIn(event);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/me/follows', { params: { query: { cursor, limit: 20 } } })
	);
	const ids = items.map((i) => i.project_id);
	const found = await followed(event, ids);
	return {
		projects: ids.flatMap((id) => (found[id] ? [listed(found[id])] : [])),
		// Hidden or deleted since, or catalog did not answer.
		missing: ids.filter((id) => !found[id]).length,
		next: next_cursor
	};
}
