import { expect, test } from 'bun:test';
import { direction, numbers, remember } from './pages.ts';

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

test('a trip goes to a page, forward or back in a list, or nowhere new', () => {
	const way = (from: string, to: string, seen?: string[]) =>
		direction(new URL(from, 'http://x'), new URL(to, 'http://x'), seen);
	expect(way('/', '/search')).toBe('page');
	expect(way('/projects/a', '/projects/b')).toBe('page');
	expect(way('/projects/a', '/projects/a/versions')).toBeUndefined();
	expect(way('/search', '/search?loader=fabric')).toBeUndefined();
	expect(way('/search', '/search?page=2')).toBe('next');
	expect(way('/search?page=3', '/search?page=2')).toBe('back');
	expect(way('/dashboard', '/dashboard?cursor=b', ['', 'b'])).toBe('next');
	expect(way('/dashboard?cursor=c', '/dashboard?cursor=b', ['', 'b', 'c'])).toBe('back');
});
