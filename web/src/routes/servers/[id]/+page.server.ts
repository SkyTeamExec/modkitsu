import { api } from '#lib/server/api.ts';
import { ok } from '#lib/server/fleet.ts';

export async function load(event) {
	const { server } = await event.parent();
	const params = { path: { id: event.params.id } };
	const [page, metrics] = await Promise.all([
		api(event).GET('/v1/servers/{id}/page', { params }),
		server.permissions?.includes('console.read')
			? ok(api(event).GET('/v1/servers/{id}/metrics', { params }))
			: undefined
	]);
	return { samples: metrics?.items ?? null, page: page.data, topic: `server.${server.id}` };
}
