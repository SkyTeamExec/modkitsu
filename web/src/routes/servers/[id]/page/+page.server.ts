import { api, ok } from '#lib/server/api.ts';

export async function load(event) {
	return {
		page: await ok(api(event).GET('/v1/servers/{id}/page', { params: { path: { id: event.params.id } } })),
		origin: event.url.origin
	};
}
