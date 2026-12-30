import { api, ok } from '#lib/server/api.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	await admin(event);
	const [plans, holders] = await Promise.all([
		ok(api(event).GET('/v1/admin/fleet/plans')),
		ok(api(event).GET('/v1/admin/fleet/holders'))
	]);
	return {
		plans: plans.items.map((p) => ({
			...p,
			holders: holders.items.filter((h) => h.plan_id === p.id).length
		}))
	};
}
