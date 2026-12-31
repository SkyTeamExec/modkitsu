import { expect, test } from 'bun:test';
import { elsewhere, numbers, remember } from './pages.ts';

test('page numbers keep the ends and what is near', () => {
	expect(numbers(1, 1)).toEqual([1]);
	expect(numbers(2, 5)).toEqual([1, 2, 3, 4, 5]);
	expect(numbers(1, 20)).toEqual([1, 2, 3, 4, null, 20]);
	expect(numbers(10, 20)).toEqual([1, null, 9, 10, 11, null, 20]);
	expect(numbers(20, 20)).toEqual([1, null, 17, 18, 19, 20]);
});

test('a list with cursors remembers the pages that were seen', () => {
	const one = remember([], '', 'b');
	expect(one).toEqual(['', 'b']);
	const two = remember(one, 'b', 'c');
	expect(two).toEqual(['', 'b', 'c']);
	expect(remember(two, 'c', null)).toEqual(['', 'b', 'c']);
	expect(remember(two, '', 'b')).toEqual(two);
	// New entries moved the pages: what came after is no longer true.
	expect(remember(two, '', 'x')).toEqual(['', 'x']);
	expect(remember([], 'somewhere', 'next')).toEqual([]);
});

test('other results and tabs are not another page', () => {
	const trip = (from: string, to: string) => elsewhere(new URL(from, 'http://x'), new URL(to, 'http://x'));
	expect(trip('/', '/search')).toBe(true);
	expect(trip('/projects/a', '/projects/b')).toBe(true);
	expect(trip('/projects/a', '/projects/a/versions')).toBe(false);
	expect(trip('/search', '/search?loader=fabric')).toBe(false);
	expect(trip('/servers/a/content?find=1', '/servers/a/content?find=1&page=2')).toBe(false);
	expect(trip('/dashboard?cursor=c', '/dashboard?cursor=b')).toBe(false);
});
