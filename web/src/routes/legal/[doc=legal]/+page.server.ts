import contentRules from '../content-rules.md?raw';
import privacy from '../privacy.md?raw';
import terms from '../terms.md?raw';
import { markdown } from '#lib/server/markdown.ts';

const documents = {
	terms: { title: 'Terms of use', source: terms },
	privacy: { title: 'Privacy', source: privacy },
	'content-rules': { title: 'Content rules', source: contentRules }
};

export function load({ params }) {
	const { title, source } = documents[params.doc];
	return { title, body: markdown(source) };
}
