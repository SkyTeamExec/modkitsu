import { LEGAL } from '#lib/legal.ts';
import { markdown } from '#lib/server/markdown.ts';

const texts = import.meta.glob<string>('../*.md', { query: '?raw', import: 'default', eager: true });

export const load = ({ params }) => ({
	title: LEGAL[params.doc].title,
	body: markdown(texts[`../${params.doc}.md`]!)
});
