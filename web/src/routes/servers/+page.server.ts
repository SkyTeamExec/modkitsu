import { api } from '#lib/server/api.ts';
import { member, narrowed, ok, platformOpen } from '#lib/server/fleet.ts';

export async function load(event) {
	const { csrf } = await member(event);
	if (!(await platformOpen(event))) return { closed: true as const, csrf };
	const { q, status, node_id, cursor } = narrowed(event.url);
	const [list, invited, plan, nodes] = await Promise.all([
		ok(api(event).GET('/v1/servers', { params: { query: { q, status, node_id, cursor } } })),
		ok(api(event).GET('/v1/me/server-invitations')),
		ok(api(event).GET('/v1/me/plan')),
		ok(api(event).GET('/v1/nodes', { params: { query: { limit: 100 } } }))
	]);
	return {
		closed: false as const,
		csrf,
		servers: list.items,
		next: list.next_cursor ?? null,
		invitations: invited.items,
		plan,
		nodes: Object.fromEntries(nodes.items.map((n) => [n.id, n.name]))
	};
}
