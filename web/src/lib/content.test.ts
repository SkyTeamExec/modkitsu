import { expect, test } from 'bun:test';
import { formatBytes, newestFirst, shorten } from './content.ts';

test('orders versions by number', () => {
	expect(newestFirst(['1.9', '1.21.4', '26.1', '1.21.10'])).toEqual(['26.1', '1.21.10', '1.21.4', '1.9']);
});

test('shortens lists and sizes', () => {
	expect(shorten(['a', 'b', 'c'], 2)).toBe('a, b +1');
	expect(shorten(['a', 'b'], 2)).toBe('a, b');
	expect(formatBytes(900)).toBe('900 B');
	expect(formatBytes(1536)).toBe('1.5 KiB');
	expect(formatBytes(250 << 20)).toBe('250.0 MiB');
});
