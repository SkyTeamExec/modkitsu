import { TYPES } from '#lib/content.ts';
import { DOCS } from '#lib/docs.ts';
import { sitemap, type Entry } from '#lib/seo.ts';
import { api, ok } from '#lib/server/api.ts';
import { kept } from '#lib/server/kept.ts';
import { posts } from '#lib/server/news.ts';

const pages = [
	'/',
	'/search',
	'/charts',
	'/launcher',
	'/about',
	'/creators',
	'/developers',
	'/help',
	'/docs',
	'/news',
	'/changelog'
];

// shortcut: the newest 5,000 projects in one file; split it (50,000 addresses are allowed in each)
// and let catalog list only addresses when there are more.
const projects = kept<Entry[]>([], async (event) => {
	const entries: Entry[] = [];
	let cursor: string | undefined;
	for (let page = 0; page < 50; page++) {
		const { items, next_cursor } = await ok(
			api(event).GET('/v1/projects', { params: { query: { limit: 100, cursor } } })
		);
		entries.push(...items.map((p) => ({ path: `/projects/${p.slug}`, changed: p.updated_at })));
		if (!next_cursor) break;
		cursor = next_cursor;
	}
	return entries;
});

export async function GET(event) {
	const entries: Entry[] = [
		...pages.map((path) => ({ path })),
		...Object.keys(TYPES).map((type) => ({ path: `/search?type=${type}` })),
		...Object.keys(DOCS).map((doc) => ({ path: `/docs/${doc}` })),
		...((await posts(event)) ?? []).map(({ slug, date }) => ({ path: `/news/${slug}`, changed: date! })),
		...(await projects.get(event))
	];
	return new Response(sitemap(event.url.origin, entries), {
		headers: { 'content-type': 'application/xml; charset=utf-8', 'cache-control': 'public, max-age=3600' }
	});
}
