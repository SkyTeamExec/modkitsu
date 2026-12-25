import { api, ok } from '#lib/server/api.ts';
import { named, people, projects } from '#lib/server/names.ts';

export async function load(event) {
	await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/moderation/queue', { params: { query: { cursor } } })
	);
	const [projectNames, names] = await Promise.all([
		projects(
			event,
			items.map((i) => i.project_id)
		),
		people(
			event,
			items.map((i) => i.submitted_by)
		)
	]);
	return {
		items: items.map((i) => ({
			...{ id: i.id, kind: i.kind, new_creator: i.new_creator },
			project: named(projectNames, i.project_id, (p) => p.title, 'Deleted project'),
			by: named(names, i.submitted_by, (u) => u.username, 'Deleted account'),
			findings: Object.values(i.findings).reduce((sum, list) => sum + (list?.length ?? 0), 0),
			files: i.files.map((f) => f.filename)
		})),
		next: next_cursor
	};
}
