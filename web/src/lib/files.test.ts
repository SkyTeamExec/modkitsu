import { expect, test } from 'bun:test';
import { freeName, opens, parent, within } from './files.ts';

test('copies get a name of their own', () => {
	expect(freeName('a.txt', [])).toBe('a.txt');
	expect(freeName('a.txt', ['A.txt'])).toBe('a - Copy.txt');
	expect(freeName('a.txt', ['a.txt', 'a - Copy.txt'])).toBe('a - Copy (2).txt');
	expect(freeName('world.old', ['world.old'], true)).toBe('world.old - Copy');
	expect(freeName('.env', ['.env'])).toBe('.env - Copy');
});

test('a folder is not moved into itself', () => {
	expect(within('world/data', 'world')).toBe(true);
	expect(within('world', 'world')).toBe(true);
	expect(within('world_nether', 'world')).toBe(false);
	expect(within('', 'world')).toBe(false);
	expect([parent('a/b/c'), parent('a')]).toEqual(['a/b', '']);
});

test('only text of a fair size is opened', () => {
	const file = { name: 'server.properties', dir: false, size: 10 };
	expect(opens(file)).toBe(true);
	expect(opens({ ...file, size: 5e6 })).toBe(false);
	expect(opens({ ...file, link: true })).toBe(false);
	expect(opens({ ...file, name: 'r.0.0.mca' })).toBe(false);
});
