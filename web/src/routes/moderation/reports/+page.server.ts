import { api, ok } from '#lib/server/api.ts';
import { people, projects } from '#lib/server/names.ts';

export async function load(event) {
	await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/moderation/reports', { params: { query: { cursor } } })
	);
	const [projectNames, names] = await Promise.all([
		projects(
			event,
			items.map((r) => r.project_id)
		),
		people(
			event,
			items.map((r) => r.reporter_id)
		)
	]);
	return {
		reports: items.map((r) => ({
			...r,
			project: projectNames[r.project_id]?.title ?? 'Deleted project',
			by: names[r.reporter_id]?.username ?? 'Deleted account'
		})),
		next: next_cursor
	};
}
