import { api, ok } from '#lib/server/api.ts';
import { cards } from '#lib/server/queue.ts';

export async function load(event) {
	await event.parent();
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const { items, next_cursor } = await ok(
		api(event).GET('/v1/moderation/reports', { params: { query: { cursor } } })
	);
	const rows = items.map((r) => ({
		...{ id: r.item_id, project_id: r.project_id, by: r.reporter_id, since: r.created_at },
		...{ reason: r.reason, open: r.status === 'open' }
	}));
	return { reports: await cards(event, rows), next: next_cursor };
}
