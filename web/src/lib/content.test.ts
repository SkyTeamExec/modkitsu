import { expect, test } from 'bun:test';
import { formatAgo, formatBytes, formatMoney, newestFirst, parseDecimal, shorten } from './content.ts';

test('orders versions by number', () => {
	expect(newestFirst(['1.9', 'b1.7.3', '1.21.4', '26.1', '1.21.10'])).toEqual([
		...['26.1', '1.21.10', '1.21.4', '1.9', 'b1.7.3']
	]);
});

test('shortens lists and sizes', () => {
	expect(shorten(['a', 'b', 'c'], 2)).toBe('a, b +1');
	expect(shorten(['a', 'b'], 2)).toBe('a, b');
	expect(formatBytes(900)).toBe('900 B');
	expect(formatBytes(1536)).toBe('1.5 KiB');
	expect(formatBytes(250 << 20)).toBe('250.0 MiB');
});

test('money and rates are whole numbers, never floats', () => {
	expect(formatMoney(0)).toBe('$0.00');
	expect(formatMoney(373_335)).toBe('$0.373335');
	expect(formatMoney(-1_500_000)).toBe('-$1.50');
	expect(formatMoney(999_999_999_999_999)).toBe('$999,999,999.999999');
	expect(parseDecimal('1234.56', 6)).toBe(1_234_560_000);
	expect(parseDecimal('0.000001', 6)).toBe(1);
	expect(parseDecimal('80', 2)).toBe(8000);
	expect(parseDecimal('82.5', 2)).toBe(8250);
	for (const bad of ['', '-1', '1.2.3', '1e3', ' 1', '1.0000001', '1,5'])
		expect(parseDecimal(bad, 6)).toBeUndefined();
});

test('says how long ago something was', () => {
	const now = Date.parse('2026-12-27T12:00:00Z');
	const says = {
		'2026-12-27T11:59:30Z': 'just now',
		'2026-12-27T12:00:30Z': 'just now',
		'2026-12-27T11:00:00Z': '1 hour ago',
		'2026-12-26T11:00:00Z': 'yesterday',
		'2026-12-25T11:00:00Z': '2 days ago',
		'2026-12-10T12:00:00Z': '2 weeks ago',
		'2024-06-01T12:00:00Z': '2 years ago'
	};
	for (const [at, text] of Object.entries(says)) expect(formatAgo(at, now)).toBe(text);
});
