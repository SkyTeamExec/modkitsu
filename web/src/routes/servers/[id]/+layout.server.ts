import { api } from '#lib/server/api.ts';
import { member, nodeOf, ok } from '#lib/server/fleet.ts';

export async function load(event) {
	const { csrf, twoFactor, session } = await member(event);
	const server = await ok(api(event).GET('/v1/servers/{id}', { params: { path: { id: event.params.id } } }));
	return { csrf, twoFactor, me: session.id, server, node: await nodeOf(event, server.node_id) };
}
