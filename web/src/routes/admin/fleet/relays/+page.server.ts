import { api, ok } from '#lib/server/api.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	await admin(event);
	const relays = await ok(api(event).GET('/v1/admin/fleet/relays'));
	return {
		relays: relays.items,
		site: event.url.origin,
		globe: event.url.searchParams.get('view') === 'globe'
	};
}
