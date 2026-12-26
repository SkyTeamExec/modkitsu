import { TYPES, type ProjectType } from '#lib/content.ts';
import { top, trending } from '#lib/server/projects.ts';

const LIMIT = 20;

export async function load(event) {
	const { searchParams } = event.url;
	const asked = searchParams.get('type') ?? '';
	const type = asked in TYPES ? (asked as ProjectType) : undefined;
	const all = searchParams.get('period') === 'all';
	// The search answers for the first 1000 projects.
	const page = Math.min(50, Math.max(1, Math.trunc(Number(searchParams.get('page'))) || 1));
	const from = (page - 1) * LIMIT;
	const best = all ? await top(event, { type, limit: LIMIT, page }) : null;
	// This week's list ends at a hundred, and comes whole.
	const week = all ? null : await trending(event, { type, limit: 100 });
	const items = best?.items ?? week?.slice(from, from + LIMIT) ?? null;
	if (!items) event.setHeaders({ 'cache-control': 'no-store' });
	return {
		...{ type: type ?? '', all, items, page, from: from + 1 },
		last: Math.ceil((best?.total ?? week?.length ?? 0) / LIMIT)
	};
}
