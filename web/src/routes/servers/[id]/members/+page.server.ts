import { api } from '#lib/server/api.ts';
import { names, ok } from '#lib/server/fleet.ts';

export async function load(event) {
	const params = { path: { id: event.params.id } };
	const [{ items: members }, { items: requests }] = await Promise.all([
		ok(api(event).GET('/v1/servers/{id}/members', { params })),
		ok(api(event).GET('/v1/servers/{id}/requests', { params }))
	]);
	return {
		members,
		requests,
		names: await names(
			event,
			[...members, ...requests].map((m) => m.user_id)
		)
	};
}
