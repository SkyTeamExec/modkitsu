import { api } from '#lib/server/api.ts';
import { member, ok, platformOpen } from '#lib/server/fleet.ts';
import { error } from '@sveltejs/kit';

export async function load(event) {
	const { csrf } = await member(event);
	if (!(await platformOpen(event))) error(404, 'Not found');
	const software = event.url.searchParams.get('loader') ?? 'paper';
	const [nodes, choices, versions, servers, plan] = await Promise.all([
		ok(api(event).GET('/v1/nodes', { params: { query: { limit: 100 } } })),
		ok(api(event).GET('/v1/loaders')),
		ok(api(event).GET('/v1/loaders/{id}/versions', { params: { path: { id: software } } })),
		ok(api(event).GET('/v1/servers', { params: { query: { limit: 100 } } })),
		ok(api(event).GET('/v1/me/plan'))
	]);
	return {
		csrf,
		nodes: nodes.items.map((n) => ({
			...n,
			// Those of others are not listed, so the node still has the last word.
			ports: servers.items.filter((s) => s.node_id === n.id).map((s) => s.port)
		})),
		choices: choices.items,
		software,
		versions: versions.items.filter((v) => v.stable).map((v) => v.id),
		plan
	};
}
