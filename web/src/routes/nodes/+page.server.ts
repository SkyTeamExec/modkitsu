import { api } from '#lib/server/api.ts';
import { member, ok, platformOpen } from '#lib/server/fleet.ts';
import { error } from '@sveltejs/kit';

export async function load(event) {
	const { csrf, twoFactor } = await member(event);
	if (!(await platformOpen(event))) error(404, 'Not found');
	const [nodes, servers, plan] = await Promise.all([
		ok(api(event).GET('/v1/nodes', { params: { query: { limit: 100 } } })),
		ok(api(event).GET('/v1/servers', { params: { query: { limit: 100 } } })),
		ok(api(event).GET('/v1/me/plan'))
	]);
	return {
		csrf,
		twoFactor,
		plan,
		nodes: nodes.items.map((n) => ({
			...n,
			servers: servers.items.filter((s) => s.node_id === n.id).length
		}))
	};
}
