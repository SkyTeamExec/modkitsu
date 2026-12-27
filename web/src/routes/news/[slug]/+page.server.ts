import { error } from '@sveltejs/kit';
import { post, posts } from '#lib/server/news.ts';

export function load({ params }) {
	const found = post(params.slug);
	if (!found) error(404, 'Not found');
	const { slug, title, date, summary, body } = found;
	const more = posts
		.filter((p) => p.slug !== slug)
		.slice(0, 3)
		.map(({ slug, date, title, summary }) => ({ slug, date, title, summary }));
	return { slug, title, date, summary, body, more };
}
