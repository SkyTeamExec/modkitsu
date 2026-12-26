import { expect, test } from 'bun:test';
import { readdirSync, readFileSync } from 'node:fs';

// Vite reads them when the site is built; a file that breaks the pattern would only fail there.
test('every post has a day, an address, a title and a summary', () => {
	const dir = new URL('../../routes/news/posts/', import.meta.url);
	const names = readdirSync(dir);
	expect(names.length).toBeGreaterThan(0);
	for (const name of names) {
		expect(name).toMatch(/^\d{4}-\d\d-\d\d-[\w-]+\.md$/);
		const [title, summary, ...rest] = readFileSync(new URL(name, dir), 'utf8')
			.replaceAll('\r', '')
			.split('\n\n');
		expect(title).toMatch(/^[^#\n]+$/);
		expect(summary).toMatch(/^[^#\n]+$/);
		expect(rest.length).toBeGreaterThan(0);
	}
});
