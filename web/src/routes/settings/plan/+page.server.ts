import { api } from '#lib/server/api.ts';
import { member, ok, platformOpen } from '#lib/server/fleet.ts';

export async function load(event) {
	const { csrf } = await member(event);
	if (!(await platformOpen(event))) return { closed: true as const, csrf };
	const [plan, plans, invoices] = await Promise.all([
		ok(api(event).GET('/v1/me/plan')),
		ok(api(event).GET('/v1/plans')),
		ok(api(event).GET('/v1/me/invoices', { params: { query: { limit: 50 } } }))
	]);
	return { closed: false as const, csrf, plan, plans: plans.items, invoices: invoices.items };
}
