import { api } from '#lib/server/api.ts';
import { ok } from '#lib/server/fleet.ts';

export async function load(event) {
	const [samples, servers] = await Promise.all([
		ok(api(event).GET('/v1/nodes/{id}/metrics', { params: { path: { id: event.params.id } } })),
		ok(api(event).GET('/v1/servers', { params: { query: { limit: 100 } } }))
	]);
	return { samples: samples.items, servers: servers.items.filter((s) => s.node_id === event.params.id) };
}
