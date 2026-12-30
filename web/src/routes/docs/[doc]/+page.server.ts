import { error } from '@sveltejs/kit';
import { DOCS, onSite, type Doc } from '#lib/docs.ts';
import { markdown } from '#lib/server/markdown.ts';

const texts = import.meta.glob<string>('../../../lib/docs/*.md', {
	query: '?raw',
	import: 'default',
	eager: true
});

export const load = ({ params }) => {
	if (!Object.hasOwn(DOCS, params.doc)) error(404, 'Not found');
	const { title, source } = DOCS[params.doc as Doc];
	const text = texts[`../../../lib/docs/${params.doc}.md`]!;
	return { title, source, body: markdown(onSite(source, text)) };
};
