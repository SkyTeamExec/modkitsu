import { posts } from '#lib/server/news.ts';

export const load = () => ({
	posts: posts.map(({ slug, date, title, summary }) => ({ slug, date, title, summary }))
});
