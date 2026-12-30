import { api, ok } from '#lib/server/api.ts';
import { names } from '#lib/server/fleet.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	await admin(event);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const [nodes, servers] = await Promise.all([
		ok(api(event).GET('/v1/admin/fleet/nodes', { params: { query: {} } })),
		ok(api(event).GET('/v1/admin/fleet/servers', { params: { query: { cursor } } }))
	]);
	return {
		nodes: nodes.items,
		servers: servers.items,
		next: servers.next_cursor ?? null,
		names: await names(event, [...new Set([...nodes.items, ...servers.items].map((x) => x.owner_id))])
	};
}
