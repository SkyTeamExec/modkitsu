import { error } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { markdown } from '#lib/server/markdown.ts';
import { posts } from '#lib/server/news.ts';

export async function load(event) {
	const path = { slug: event.params.slug };
	const [{ data, problem }, all] = await Promise.all([
		attempt(api(event).GET('/v1/news/{slug}', { params: { path } })),
		posts(event)
	]);
	if (!data) error(problem?.status === 404 ? 404 : 503, 'Not available');
	const { slug, title, date, summary, body = '', banner } = data;
	const more = (all ?? []).filter((p) => p.slug !== slug).slice(0, 3);
	return { slug, title, date, summary, banner, body: markdown(body), more };
}
