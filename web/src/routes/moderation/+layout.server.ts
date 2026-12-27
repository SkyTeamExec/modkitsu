import { api } from '#lib/server/api.ts';
import { part } from '#lib/server/projects.ts';
import { staff } from '#lib/server/session.ts';

export async function load(event) {
	await staff(event);
	return { waiting: await part('moderation', api(event).GET('/v1/moderation/summary')) };
}
