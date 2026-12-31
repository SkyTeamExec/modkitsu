import { api, ok } from '#lib/server/api.ts';
import { admin } from '#lib/server/session.ts';

const RANGES = ['1h', '24h', '7d', '30d'] as const;

export async function load(event) {
	await admin(event);
	const path = { id: event.params.id };
	const range = RANGES.find((r) => r === event.url.searchParams.get('range')) ?? '24h';
	const call = api(event);
	const [relay, metrics, all] = await Promise.all([
		ok(call.GET('/v1/admin/fleet/relays/{id}', { params: { path } })),
		ok(call.GET('/v1/admin/fleet/relays/{id}/metrics', { params: { path, query: { range } } })),
		ok(call.GET('/v1/admin/fleet/relays'))
	]);
	const names = Object.fromEntries(all.items.map((r) => [r.id, r.name]));
	return { relay, metrics, names, range, site: event.url.origin };
}
