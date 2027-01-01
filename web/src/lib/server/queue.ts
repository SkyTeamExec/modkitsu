import type { RequestEvent } from '@sveltejs/kit';
import { api, ok, type ReviewItem } from '#lib/server/api.ts';
import { picture } from '#lib/server/images.ts';
import { named, people, wholeProjects } from '#lib/server/names.ts';

type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress' | 'url'>;
type About = { project_id: string; by: string | null };

/** Rows of a moderation list with the project they are about and who sent them. */
export async function cards<T extends About>(event: Event, rows: T[]) {
	const [projects, names] = await Promise.all([
		wholeProjects(
			event,
			rows.map((r) => r.project_id)
		),
		people(
			event,
			rows.map((r) => r.by)
		)
	]);
	return rows.map((row) => {
		const project = projects[row.project_id];
		return {
			...row,
			title: named(projects, row.project_id, (p) => p.title, 'Deleted project'),
			summary: project?.summary ?? '',
			slug: project?.slug,
			type: project?.type ?? ('mod' as const),
			icon: picture(project?.icon ?? '', 'icon'),
			by: named(names, row.by, (u) => u.username, 'Deleted account')
		};
	});
}

type Findings = ReviewItem['findings'];
const count = (findings: Findings) =>
	Object.values(findings).reduce((sum, list) => sum + (list?.length ?? 0), 0);
/** How many things the scan points at, in everything that is published by one decision. */
export const warnings = (item: Pick<ReviewItem, 'findings' | 'others'>) =>
	count(item.findings) + item.others.reduce((sum, other) => sum + count(other.findings), 0);

/** What waits for a decision, the oldest first. */
export async function queue(event: Event, kind: 'project' | 'version') {
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/moderation/queue', { params: { query: { kind, cursor } } })
	);
	const rows = items.map((i) => ({
		...{ id: i.id, project_id: i.project_id, by: i.submitted_by, since: i.created_at },
		...{ warnings: warnings(i), versions: 1 + i.others.length }
	}));
	return { items: await cards(event, rows), next: next_cursor };
}
