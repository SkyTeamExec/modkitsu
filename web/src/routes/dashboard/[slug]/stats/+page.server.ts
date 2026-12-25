import { api, ok } from '#lib/server/api.ts';

export async function load(event) {
	const { project } = await event.parent();
	const stats = await ok(api(event).GET('/v1/projects/{id}/stats', { params: { path: { id: project.id } } }));
	return { days: stats.items.map((d) => ({ ...d, id: d.day })), totals: stats.totals };
}
