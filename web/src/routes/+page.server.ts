import { cards } from '#lib/server/cards.ts';
import { recent, top, trending } from '#lib/server/projects.ts';

export async function load(event) {
	const [best, week, fresh] = await Promise.all([
		top(event, { limit: 10 }),
		trending(event, { limit: 10 }),
		recent(event, 8).then((rows) => rows && cards(event, rows))
	]);
	return { top: best?.items ?? null, week, recent: fresh };
}
