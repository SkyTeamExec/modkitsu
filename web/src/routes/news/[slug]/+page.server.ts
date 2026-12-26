import { error } from '@sveltejs/kit';
import { post } from '#lib/server/news.ts';

export function load({ params }) {
	const found = post(params.slug);
	if (!found) error(404, 'Not found');
	const { title, date, summary, body } = found;
	return { title, date, summary, body };
}
