import { api, ok } from '#lib/server/api.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	const session = await admin(event);
	const [settings, plans] = await Promise.all([
		ok(api(event).GET('/v1/admin/fleet/settings')),
		ok(api(event).GET('/v1/admin/fleet/plans'))
	]);
	return { csrf: session.csrf_token ?? '', open: settings.open, plans: plans.items };
}
