import { expect, test } from 'bun:test';
import { DOCS, onSite } from '../src/lib/docs.ts';

const read = (path: string) => Bun.file(new URL(path, import.meta.url)).text();

test('the copies on the site are those of the repository: run `bun run docs` after changing one', async () => {
	for (const [name, { source }] of Object.entries(DOCS))
		expect(await read(`../src/lib/docs/${name}.md`)).toBe(await read(`../../${source}`));
});

test('links lead to the page on the site, or else to the repository', () => {
	const made = onSite(
		'docs/development.md',
		'# Title\nSee [a](architecture.md), [b](../api/openapi.yaml), [c](runbooks/), [d](#x) and [e](https://bun.sh).'
	);
	expect(made).toBe(
		'See [a](/docs/architecture), [b](https://github.com/SkyTeamExec/modkitsu/blob/main/api/openapi.yaml), [c](https://github.com/SkyTeamExec/modkitsu/tree/main/docs/runbooks/), [d](#x) and [e](https://bun.sh).'
	);
});
