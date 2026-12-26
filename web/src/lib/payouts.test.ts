import { expect, test } from 'bun:test';
import { monthly } from './payouts.ts';

const entries = [
	{ period: '', amount_micros: -5 }, // a withdrawal belongs to no month
	{ period: '2026-11', amount_micros: 30 },
	{ period: '2026-11', amount_micros: -10 },
	{ period: '2026-10', amount_micros: 7 },
	{ period: '2026-09', amount_micros: 4 }
];

test('months are summed, oldest first', () => {
	expect(monthly(entries)).toEqual([
		['2026-09', 4],
		['2026-10', 7],
		['2026-11', 20]
	]);
	expect(monthly([])).toEqual([]);
});

test('a month that may go on over the edge of a page is left out', () => {
	expect(monthly(entries, { older: true }).map(([m]) => m)).toEqual(['2026-10', '2026-11']);
	expect(monthly(entries, { newer: true }).map(([m]) => m)).toEqual(['2026-09', '2026-10']);
});
