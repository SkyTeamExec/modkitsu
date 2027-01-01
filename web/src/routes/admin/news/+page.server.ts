import { error } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { admin } from '#lib/server/session.ts';

export async function load(event) {
	const { csrf } = await admin(event);
	const { data } = await attempt(api(event).GET('/v1/admin/news'));
	if (!data) error(503, 'Not available');
	return { token: csrf['X-CSRF-Token'], posts: data.items };
}
