import { api, ok } from '#lib/server/api.ts';
import { byOwner, names } from '#lib/server/fleet.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	await admin(event);
	const query = await byOwner(event);
	if (!query) return { items: [], next: null, names: {} };
	const list = await ok(api(event).GET('/v1/admin/fleet/servers', { params: { query } }));
	return {
		items: list.items,
		next: list.next_cursor ?? null,
		names: await names(
			event,
			list.items.map((x) => x.owner_id)
		)
	};
}
