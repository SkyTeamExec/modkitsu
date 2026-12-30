import { api } from '#lib/server/api.ts';
import { ok } from '#lib/server/fleet.ts';

export async function load(event) {
	const { items } = await ok(
		api(event).GET('/v1/servers/{id}/metrics', { params: { path: { id: event.params.id } } })
	);
	return { samples: items };
}
