import { api, ok } from '#lib/server/api.ts';
import { names } from '#lib/server/fleet.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	await admin(event);
	const [settings, overview, plans, holders, payments] = await Promise.all([
		ok(api(event).GET('/v1/admin/fleet/settings')),
		ok(api(event).GET('/v1/admin/fleet/overview')),
		ok(api(event).GET('/v1/admin/fleet/plans')),
		ok(api(event).GET('/v1/admin/fleet/holders')),
		ok(api(event).GET('/v1/admin/fleet/payments'))
	]);
	const people = [...holders.items, ...payments.items].flatMap((x) => x.user_id ?? []);
	return {
		open: settings.open,
		overview,
		plans: plans.items,
		holders: holders.items.map((h) => ({ ...h, id: h.user_id })),
		payments: payments.items,
		names: await names(event, [...new Set(people)])
	};
}
