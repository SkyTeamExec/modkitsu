import { api } from '#lib/server/api.ts';
import { outside } from '#lib/server/images.ts';
import { markdown } from '#lib/server/markdown.ts';
import { cards } from '#lib/server/cards.ts';

export async function load(event) {
	const { project } = await event.parent();
	// Only an extra: a draft has no similar projects, and the index may be down.
	const similar = await api(event)
		.GET('/v1/projects/{id}/similar', { params: { path: { id: project.id }, query: { limit: 4 } } })
		.then(({ data }) => cards(event, data?.items ?? []))
		.catch(() => []);
	return { body: markdown(project.body_md, outside), similar };
}
