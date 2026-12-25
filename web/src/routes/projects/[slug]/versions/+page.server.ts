import { api, ok } from '#lib/server/api.ts';

export async function load(event) {
	const { project } = await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/projects/{id}/versions', { params: { path: { id: project.id }, query: { cursor } } })
	);
	return { versions: items, next: next_cursor, paged: cursor !== undefined };
}
