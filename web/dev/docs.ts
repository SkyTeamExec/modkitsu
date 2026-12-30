// `bun run docs`: copies the documentation of the repository to where the web app can read it.
import { DOCS } from '../src/lib/docs.ts';

for (const [name, { source }] of Object.entries(DOCS))
	await Bun.write(
		new URL(`../src/lib/docs/${name}.md`, import.meta.url),
		Bun.file(new URL(`../../${source}`, import.meta.url))
	);
