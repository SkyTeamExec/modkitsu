import { admin } from '#lib/server/session.ts';

export async function load(event) {
	return { csrf: (await admin(event)).csrf_token ?? '' };
}
