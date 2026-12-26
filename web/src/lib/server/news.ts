import { markdown } from '#lib/server/markdown.ts';

// One file for each post, named after its day and address. The first line is the title,
// the second paragraph says what it is about.
const files = import.meta.glob<string>('../../routes/news/posts/*.md', {
	query: '?raw',
	import: 'default',
	eager: true
});

export const posts = Object.entries(files)
	.map(([path, source]) => {
		const [, date, slug] = /(\d{4}-\d\d-\d\d)-([\w-]+)\.md$/.exec(path)!;
		const [title, summary, ...rest] = source.replaceAll('\r', '').split('\n\n');
		return { slug: slug!, date: date!, title: title!, summary: summary!, source: rest.join('\n\n') };
	})
	.sort((a, b) => b.date.localeCompare(a.date) || b.slug.localeCompare(a.slug));

export function post(slug: string) {
	const found = posts.find((p) => p.slug === slug);
	return found && { ...found, body: markdown(found.source) };
}
