import { api } from '#lib/server/api.ts';
import { markdown } from '#lib/server/markdown.ts';
import { listed } from '#lib/server/projects.ts';

export async function load(event) {
	const { project } = await event.parent();
	// Only an extra: a draft has no similar projects, and the index may be down.
	const similar = await api(event)
		.GET('/v1/projects/{id}/similar', { params: { path: { id: project.id }, query: { limit: 5 } } })
		.then(({ data }) => data?.items.map(listed) ?? [])
		.catch(() => []);
	return { body: markdown(project.body_md), similar };
}
