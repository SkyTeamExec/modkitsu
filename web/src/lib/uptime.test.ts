import { expect, test } from 'bun:test';
import { uptime } from './uptime.ts';

const now = Date.UTC(2027, 0, 1, 12);

test('thirty days, the last one today, with gaps where nothing was measured', () => {
	const u = uptime(
		[
			{ day: '2027-01-01', checks: 100, up: 100 },
			{ day: '2026-12-31', checks: 100, up: 90 }
		],
		now
	);
	expect(u.days).toHaveLength(30);
	expect(u.days[29]).toEqual({ day: '2027-01-01', share: 1, state: 'good' });
	expect(u.days[28]).toEqual({ day: '2026-12-31', share: 0.9, state: 'bad' });
	expect(u.days[0]).toEqual({ day: '2026-12-03', share: null, state: 'none' });
	expect(u.share).toBe('95.00%');
});

test('one missed check is not rounded up to all', () => {
	expect(uptime([{ day: '2027-01-01', checks: 100_000, up: 99_999 }], now).share).toBe('99.99%');
	expect(uptime([], now).share).toBeNull();
});
