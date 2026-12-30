import { api } from '#lib/server/api.ts';
import { member, narrowed, ok, platformOpen } from '#lib/server/fleet.ts';
import { error } from '@sveltejs/kit';

export async function load(event) {
	const { csrf, twoFactor } = await member(event);
	if (!(await platformOpen(event))) error(404, 'Not found');
	const { q, online, cursor } = narrowed(event.url);
	const [nodes, plan] = await Promise.all([
		ok(api(event).GET('/v1/nodes', { params: { query: { q, online, cursor } } })),
		ok(api(event).GET('/v1/me/plan'))
	]);
	return {
		csrf,
		twoFactor,
		plan,
		nodes: nodes.items,
		next: nodes.next_cursor ?? null
	};
}
