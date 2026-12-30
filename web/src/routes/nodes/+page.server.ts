import { api } from '#lib/server/api.ts';
import { member, names, ok, platformOpen } from '#lib/server/fleet.ts';
import { error } from '@sveltejs/kit';

export async function load(event) {
	const { csrf, twoFactor } = await member(event);
	if (!(await platformOpen(event))) error(404, 'Not found');
	const { items } = await ok(api(event).GET('/v1/nodes', { params: { query: { limit: 100 } } }));
	const members = await Promise.all(
		items.map(
			async (n) =>
				(await ok(api(event).GET('/v1/nodes/{id}/members', { params: { path: { id: n.id } } }))).items
		)
	);
	const samples = await Promise.all(
		items.map(
			async (n) =>
				(await ok(api(event).GET('/v1/nodes/{id}/metrics', { params: { path: { id: n.id } } }))).items
		)
	);
	return {
		csrf,
		twoFactor,
		nodes: items,
		members,
		samples,
		names: await names(
			event,
			members.flat().map((m) => m.user_id)
		)
	};
}
