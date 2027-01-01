import { api } from '#lib/server/api.ts';
import { cards } from '#lib/server/cards.ts';
import { recent, top, trending } from '#lib/server/projects.ts';

export async function load(event) {
	const [best, week, fresh, hosting] = await Promise.all([
		top(event, { limit: 10 }),
		trending(event, { limit: 10 }),
		recent(event, 8).then((rows) => rows && cards(event, rows)),
		// Without relays, or without the service, the globe is left out.
		api(event)
			.GET('/v1/status')
			.then((answer) => answer.data)
			.catch(() => undefined)
	]);
	const relays = hosting?.relays.map(({ country, online }) => ({ country, online })) ?? [];
	return { top: best?.items ?? null, week, recent: fresh, relays, links: hosting?.links ?? [] };
}
