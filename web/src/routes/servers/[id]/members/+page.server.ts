import { api } from '#lib/server/api.ts';
import { names, ok } from '#lib/server/fleet.ts';

export async function load(event) {
	const { items } = await ok(
		api(event).GET('/v1/servers/{id}/members', { params: { path: { id: event.params.id } } })
	);
	return {
		members: items,
		names: await names(
			event,
			items.map((m) => m.user_id)
		)
	};
}
