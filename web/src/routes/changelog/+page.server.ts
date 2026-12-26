import source from './changelog.md?raw';
import { markdown } from '#lib/server/markdown.ts';

// "## day" begins an entry. The headings in it are one level deeper than the renderer expects.
const entries = source
	.replaceAll('\r', '')
	.split(/^## /m)
	.slice(1)
	.map((entry) => ({
		day: entry.slice(0, 10),
		body: markdown(entry.slice(10).replaceAll(/^### /gm, '## '))
	}));

export const load = () => ({ entries });
