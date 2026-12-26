import { recent, top, trending } from '#lib/server/projects.ts';

export async function load(event) {
	const [best, week, fresh] = await Promise.all([
		top(event, { limit: 10 }),
		trending(event, { limit: 10 }),
		recent(event, 8)
	]);
	return { top: best?.items ?? null, week, recent: fresh };
}
