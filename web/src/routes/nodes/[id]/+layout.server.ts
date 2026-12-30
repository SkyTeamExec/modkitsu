import { api } from '#lib/server/api.ts';
import { member, ok } from '#lib/server/fleet.ts';

export async function load(event) {
	const { csrf, twoFactor } = await member(event);
	const node = await ok(api(event).GET('/v1/nodes/{id}', { params: { path: { id: event.params.id } } }));
	return { csrf, twoFactor, node };
}
